// Copyright 2025 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package recorder

import (
	"context"
	"fmt"
	"time"

	"cloud.google.com/go/spanner"
	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/span"

	"go.chromium.org/luci/resultdb/internal/config"
	"go.chromium.org/luci/resultdb/internal/masking"
	"go.chromium.org/luci/resultdb/internal/permissions"
	"go.chromium.org/luci/resultdb/internal/workunits"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
)

// BatchCreateWorkUnits implements pb.RecorderServer.
func (s *recorderServer) BatchCreateWorkUnits(ctx context.Context, in *pb.BatchCreateWorkUnitsRequest) (*pb.BatchCreateWorkUnitsResponse, error) {
	if err := validateBatchCreateWorkUnitsPermissions(ctx, in); err != nil {
		return nil, err
	}
	cfg, err := config.Service(ctx)
	if err != nil {
		return nil, err
	}
	if err := validateBatchCreateWorkUnitsRequest(in, cfg); err != nil {
		return nil, appstatus.BadRequest(err)
	}
	ids, err := createWorkUnitsIdempotent(ctx, in, s.ExpectedResultsExpiration)
	if err != nil {
		return nil, err
	}

	// TODO: The response is read in a separate transaction
	// from the creation. This means a duplicate request may not receive an
	// identical response if the invocation was updated in the meantime.
	// While AIP-155 (https://google.aip.dev/155#stale-success-responses)
	// permits returning the most current data, we could instead construct the
	// response from the request data for better consistency.
	wuRows, err := workunits.ReadBatch(span.Single(ctx), ids, workunits.AllFields)
	if err != nil {
		return nil, err
	}
	workUnits := make([]*pb.WorkUnit, len(in.Requests))
	updateTokens := make([]string, len(in.Requests))
	for i, id := range ids {
		token, err := generateWorkUnitUpdateToken(ctx, id)
		if err != nil {
			return nil, err
		}
		updateTokens[i] = token
		workUnits[i] = masking.WorkUnit(wuRows[i], permissions.FullAccess, pb.WorkUnitView_WORK_UNIT_VIEW_FULL)
	}
	return &pb.BatchCreateWorkUnitsResponse{
		WorkUnits:    workUnits,
		UpdateTokens: updateTokens,
	}, nil
}

// createWorkUnitsIdempotent atomically creates the work units in the request.
// The operation is idempotent: if the work units already exist with the same
// request ID, the creation is skipped.
func createWorkUnitsIdempotent(
	ctx context.Context,
	in *pb.BatchCreateWorkUnitsRequest,
	uninterestingTestVerdictsExpirationTime time.Duration,
) (createdIDs []workunits.ID, err error) {
	now := clock.Now(ctx)
	createdBy := string(auth.CurrentIdentity(ctx))

	parentIDs := make([]workunits.ID, 0, len(in.Requests))
	ids := make([]workunits.ID, 0, len(in.Requests))
	for _, r := range in.Requests {
		parentID := workunits.MustParseName(r.Parent)
		createdID := workunits.ID{
			RootInvocationID: parentID.RootInvocationID,
			WorkUnitID:       r.WorkUnitId,
		}
		parentIDs = append(parentIDs, parentID)
		ids = append(ids, createdID)
	}
	_, err = mutateWorkUnitsForCreate(ctx, parentIDs, ids, func(ctx context.Context) error {
		dedup, err := deduplicateCreateWorkUnits(ctx, ids, in.RequestId, createdBy)
		if err != nil {
			return err
		}
		if dedup {
			// This call should be deduplicated, do not write to database.
			return nil
		}
		for i, r := range in.Requests {
			wu := r.WorkUnit
			state := wu.State
			if state == pb.WorkUnit_STATE_UNSPECIFIED {
				state = pb.WorkUnit_ACTIVE
			}
			deadline := wu.Deadline.AsTime()
			if wu.Deadline == nil {
				deadline = now.Add(defaultDeadlineDuration)
			}

			wuRow := &workunits.WorkUnitRow{
				ID:                 ids[i],
				ParentWorkUnitID:   spanner.NullString{Valid: true, StringVal: parentIDs[i].WorkUnitID},
				State:              state,
				Realm:              wu.Realm,
				CreatedBy:          createdBy,
				Deadline:           deadline,
				CreateRequestID:    in.RequestId,
				ModuleID:           wu.ModuleId,
				ProducerResource:   wu.ProducerResource,
				Tags:               wu.Tags,
				Properties:         wu.Properties,
				Instructions:       wu.Instructions,
				ExtendedProperties: wu.ExtendedProperties,
			}
			legacyCreateOpts := workunits.LegacyCreateOptions{
				ExpectedTestResultsExpirationTime: now.Add(uninterestingTestVerdictsExpirationTime),
			}
			span.BufferWrite(ctx, workunits.Create(wuRow, legacyCreateOpts)...)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

func validateBatchCreateWorkUnitsPermissions(ctx context.Context, req *pb.BatchCreateWorkUnitsRequest) error {
	// Only perform minimal validation necessary to verify permissions. Full validation
	// will be performed in validateBatchCreateWorkUnitsRequest.

	// For denial of service reasons, drop large requests early.
	if err := pbutil.ValidateBatchRequestCountAndSize(req.Requests); err != nil {
		return appstatus.BadRequest(errors.Fmt("requests: %w", err))
	}

	// Make sure requests fit our basic structure:
	// - each request must have valid parent and work unit IDs
	// - each request must create a different work unit
	// - if requests are 'chained' in that one work unit relies on a parent
	//   created by another, they must be in the assumed creation order and
	//   there can't be any cycles.
	requestOrdering, err := validateRequestIDsUniquenessAndOrdering(req)
	if err != nil {
		return appstatus.BadRequest(err)
	}

	// Early validation of the update and inclusion tokens to generate
	// more helpful errors. Full validation in beginVerifyCreateWorkUnitPermissions.
	inclusionToken, updateToken, err := extractInclusionOrUpdateToken(ctx)
	if err != nil {
		// InvalidArgument or Unauthenticated appstatus error.
		return err
	}
	if updateToken != "" {
		// Ensure the requests are ones we could authorise with a single update
		// token.
		_, err = validateSameUpdateTokenState(requestOrdering.parentIDs)
		if err != nil {
			return appstatus.BadRequest(err)
		}
	} else if inclusionToken != "" {
		// Ensure the requests are ones we could authorise with a single inclusion
		// token.
		err = validateSameInclusionTokenState(requestOrdering.parentIDs)
		if err != nil {
			return appstatus.BadRequest(err)
		}
	} else {
		panic("logic error: either update token or inclusion token should have been extracted")
	}

	// Start validating permissions.
	parentIDsToRead := workunits.NewIDSet()
	knownRealms := make(map[workunits.ID]string)
	for i, r := range req.Requests {
		requestPath := fmt.Sprintf("requests[%d]", i)
		if err := beginVerifyCreateWorkUnitPermissions(ctx, r, requestPath); err != nil {
			return err
		}

		parentID := requestOrdering.parentIDs[i]
		createIdx, ok := requestOrdering.createdIDsToIndex[parentID]
		if ok {
			if createIdx >= i {
				// There could be a cycle in the work unit graph that is being created.
				// This should have been excluded already in validateRequestUniquenessAndOrdering.
				panic("logic error: possible work unit cycle not identified by validateRequestUniquenessAndOrdering")
			}
			// This request refers to a parent created by an earlier request. Fetch the realm
			// from that request. This access is safe as it has been validated by
			// beginVerifyCreateWorkUnitPermissions already.
			knownRealms[parentID] = req.Requests[createIdx].WorkUnit.Realm
		} else {
			parentIDsToRead.Add(parentID)
		}
	}

	// Read the realms of parent work units which are not being created in this request.
	// Even though this read is occurring in a different transaction, it is not susceptible to
	// TOC-TOU vulnerabilities as the realm is immutable.
	readRealms, err := workunits.ReadRealms(span.Single(ctx), parentIDsToRead.ToSlice())
	if err != nil {
		return err
	}

	// Finish validating permissions.
	for i, r := range req.Requests {
		var parentRealm string
		parentID := requestOrdering.parentIDs[i]
		parentRealm, ok := knownRealms[parentID]
		if !ok {
			parentRealm = readRealms[parentID]
		}

		requestPath := fmt.Sprintf("requests[%d]", i)
		if err := completeVerifyWorkUnitPermissions(ctx, r, requestPath, parentRealm); err != nil {
			return err
		}
	}
	return nil
}

func validateBatchCreateWorkUnitsRequest(req *pb.BatchCreateWorkUnitsRequest, cfg *config.CompiledServiceConfig) error {
	if req.RequestId == "" {
		// Request ID is required to ensure requests are treated idempotently
		// in case of inevitable retries.
		return errors.Fmt("request_id: unspecified (please provide a per-request UUID to ensure idempotence)")
	}
	if err := pbutil.ValidateRequestID(req.RequestId); err != nil {
		return errors.Fmt("request_id: %w", err)
	}

	for i, r := range req.Requests {
		// Validate the sub-request.
		// The request ID is not specified on the sub-request as it is already
		// specified on the parent.
		if err := validateCreateWorkUnitRequest(r, cfg, false /*requireRequestID*/); err != nil {
			return errors.Fmt("requests[%d]: %w", i, err)
		}
		if r.RequestId != "" && r.RequestId != req.RequestId {
			return errors.Fmt("requests[%d]: request_id: inconsistent with top-level request_id", i)
		}
	}
	return nil
}

type batchCreateWorkUnitIDs struct {
	parentIDs         []workunits.ID
	createdIDsToIndex map[workunits.ID]int
}

// validateRequestIDsUniquenessAndOrdering validates:
//   - the work units to be created are unique
//   - there are no cycles in the work units to be created (via a request
//     order that matches the expected creation order)
//   - the parent and work unit IDs to be created are structurally valid
func validateRequestIDsUniquenessAndOrdering(req *pb.BatchCreateWorkUnitsRequest) (batchCreateWorkUnitIDs, error) {
	parentIDs := make([]workunits.ID, len(req.Requests))
	createdIDsToIndex := make(map[workunits.ID]int, len(req.Requests))
	for i, r := range req.Requests {
		parentID, err := workunits.ParseName(r.Parent)
		if err != nil {
			return batchCreateWorkUnitIDs{}, errors.Fmt("requests[%d]: parent: %w", i, err)
		}
		if err := pbutil.ValidateWorkUnitID(r.WorkUnitId); err != nil {
			return batchCreateWorkUnitIDs{}, errors.Fmt("requests[%d]: work_unit_id: %w", i, err)
		}
		parentIDs[i] = parentID
		createdID := workunits.ID{
			RootInvocationID: parentID.RootInvocationID,
			WorkUnitID:       r.WorkUnitId,
		}
		if createIdx, ok := createdIDsToIndex[createdID]; ok {
			return batchCreateWorkUnitIDs{}, errors.Fmt("requests[%d]: work_unit_id: duplicates work unit id %q from requests[%d]", i, r.WorkUnitId, createIdx)
		}
		if createdID == parentID {
			return batchCreateWorkUnitIDs{}, errors.Fmt("requests[%d]: parent: cannot refer to the work unit created in requests[%d]", i, i)
		}
		createdIDsToIndex[createdID] = i
	}
	for i := range req.Requests {
		parentID := parentIDs[i]
		idx, ok := createdIDsToIndex[parentID]
		if ok && idx >= i {
			// This parent is created in the same request, but at a later offset.
			return batchCreateWorkUnitIDs{}, errors.Fmt("requests[%d]: parent: cannot refer to work unit created in the later request requests[%d], please order requests to match expected creation order", i, idx)
		}
	}
	return batchCreateWorkUnitIDs{
		parentIDs:         parentIDs,
		createdIDsToIndex: createdIDsToIndex,
	}, nil
}

// mutateWorkUnitsForCreate provides a transactional wrapper for creating work units.
//
// It ensures that modifications happen only if the parent work unit is ACTIVE.
// For parents created in the same batch request, the state check is skipped as they
// don't exist in the database yet.
//
// Both the parentIDs and newIDs slices must be corresponding the BatchCreateWorkUnits.requests
// (i.e. parentIDs[i] and  newIDs[i] are the parent ID and work unit ID in BatchCreateWorkUnits.requests[i])
//
// On success, it returns the Spanner commit timestamp.
func mutateWorkUnitsForCreate(ctx context.Context, parentIDs []workunits.ID, newIDs []workunits.ID, f func(context.Context) error) (time.Time, error) {
	newIDSet := workunits.NewIDSet(newIDs...)
	parentsToCheckSet := workunits.NewIDSet(parentIDs...)
	// Only check parents that are not being created in this batch.
	parentsToCheckSet.RemoveAll(newIDSet)
	parentsToCheck := parentsToCheckSet.ToSlice()

	commitTimestamp, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
		states, err := workunits.ReadStates(ctx, parentsToCheck)
		if err != nil {
			return err
		}
		for i, st := range states {
			if st != pb.WorkUnit_ACTIVE {
				return appstatus.Errorf(codes.FailedPrecondition, "parent %q is not active", parentsToCheck[i].Name())
			}
		}
		return f(ctx)
	})
	if err != nil {
		return time.Time{}, err
	}
	return commitTimestamp, nil
}

func deduplicateCreateWorkUnits(ctx context.Context, ids []workunits.ID, requestID, createdBy string) (shouldDedup bool, err error) {
	results, err := workunits.ReadRequestIDsAndCreatedBys(ctx, ids)
	if err != nil {
		return false, err
	}
	var exampleExistWorkUnit *workunits.ID
	existCount := 0
	for i := range ids {
		if results[i] == nil {
			// Work unit ID doesn't exist yet.
			continue
		}
		if exampleExistWorkUnit == nil {
			exampleExistWorkUnit = &ids[i]
		}
		existCount += 1
		if results[i].RequestID != requestID || results[i].CreatedBy != createdBy {
			// Work unit with the same id exist, and is not created with the same requestID and creator.
			return false, appstatus.Errorf(codes.AlreadyExists, "%q already exists with different requestID or creator", ids[i].Name())
		}
	}
	if existCount == 0 {
		// Do not deduplicate, none of the id exists.
		return false, nil
	}
	if existCount != len(ids) {
		// some ids already exist, but some doesn't exist.
		// Could happen if someone sent two different but overlapping batch create
		// requests, but reused the request_id.
		return false, appstatus.Errorf(codes.AlreadyExists, "some work units already exist (eg. %q)", exampleExistWorkUnit.Name())
	}
	// All id exist, deduplicate this call.
	return true, nil
}

// validateSameUpdateTokenState validates all work units share the same update token state.
// If the method succeeds, the value of the shared state is returned.
func validateSameUpdateTokenState(parents []workunits.ID) (state string, err error) {
	s := workUnitUpdateTokenState(parents[0])
	for i, p := range parents {
		// Validate all requests have the same root invocation ID. This will catch
		// a subset of the cases and is more understandable than the update token error below.
		if p.RootInvocationID != parents[0].RootInvocationID {
			return "", errors.Fmt("requests[%d]: parent: all requests must be for creations in the same root invocation", i)
		}

		if s != workUnitUpdateTokenState(p) {
			return "", errors.Fmt("requests[%d]: parent %q requires a different update token to requests[0].parent %q, but this RPC only accepts one update token", i, p.Name(), parents[0].Name())
		}
	}
	return s, nil
}

func validateSameInclusionTokenState(parents []workunits.ID) (err error) {
	s := workUnitInclusionTokenState(parents[0])
	for i, p := range parents {
		// Validate all requests have the same root invocation ID. This will catch
		// a subset of the cases and is more understandable than the inclusion token error below.
		if p.RootInvocationID != parents[0].RootInvocationID {
			return errors.Fmt("requests[%d]: parent: all requests must be for creations in the same root invocation", i)
		}
		if s != workUnitInclusionTokenState(p) {
			return errors.Fmt("requests[%d]: parent %q requires a different inclusion token to requests[0].parent %q, but this RPC only accepts one inclusion token", i, p.Name(), parents[0].Name())
		}
	}
	return nil
}
