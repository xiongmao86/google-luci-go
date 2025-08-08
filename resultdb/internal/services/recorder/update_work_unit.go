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

	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/proto/mask"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/server/auth/realms"

	"go.chromium.org/luci/resultdb/internal/rootinvocations"
	"go.chromium.org/luci/resultdb/internal/workunits"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
)

// UpdateWorkUnit implements pb.RecorderServer.
func (s *recorderServer) UpdateWorkUnit(ctx context.Context, in *pb.UpdateWorkUnitRequest) (*pb.WorkUnit, error) {

	return nil, appstatus.Error(codes.Unimplemented, "not yet implemented")
}

func validateUpdateWorkUnitRequest(ctx context.Context, req *pb.UpdateWorkUnitRequest) error {
	// Work unit name already been validated in verifyUpdateWorkUnitPermissions.
	if len(req.UpdateMask.GetPaths()) == 0 {
		return errors.New("update_mask: paths is empty")
	}
	updateMask, err := mask.FromFieldMask(req.UpdateMask, req.WorkUnit, mask.AdvancedSemantics(), mask.ForUpdate())
	if err != nil {
		return errors.Fmt("update_mask: %w", err)
	}

	for path, submask := range updateMask.Children() {
		if err := validateUpdateInvocationRequestSubmask(path, submask); err != nil {
			return err
		}
		switch path {
		// The cases in this switch statement must be synchronized with a
		// similar switch statement in UpdateInvocation implementation.

		case "deadline":
			if err := validateInvocationDeadline(req.Invocation.GetDeadline(), now); err != nil {
				return errors.Fmt("invocation: deadline: %w", err)
			}

		case "module_id":
			if req.Invocation.ModuleId != nil {
				if err := pbutil.ValidateModuleIdentifierForStorage(req.Invocation.ModuleId); err != nil {
					return errors.Fmt("invocation: module_id: %w", err)
				}
				if err := validateModuleIdentifierAgainstConfig(req.Invocation.ModuleId, cfg); err != nil {
					return errors.Fmt("invocation: module_id: %w", err)
				}
			}

		case "bigquery_exports":
			for i, bqExport := range req.Invocation.GetBigqueryExports() {
				if err := pbutil.ValidateBigQueryExport(bqExport); err != nil {
					return errors.Fmt("invocation: bigquery_exports[%d]: %w", i, err)
				}
			}

		case "properties":
			if err := pbutil.ValidateInvocationProperties(req.Invocation.Properties); err != nil {
				return errors.Fmt("invocation: properties: %w", err)
			}

		case "source_spec":
			if err := pbutil.ValidateSourceSpec(req.Invocation.SourceSpec); err != nil {
				return errors.Fmt("invocation: source_spec: %w", err)
			}

		case "baseline_id":
			if req.Invocation.BaselineId != "" {
				if err := pbutil.ValidateBaselineID(req.Invocation.BaselineId); err != nil {
					return errors.Fmt("invocation: baseline_id: %w", err)
				}
			}

		case "realm":
			if req.Invocation.Realm == "" {
				return errors.New("invocation: realm: unspecified")
			}
			if err := realms.ValidateRealmName(req.Invocation.Realm, realms.GlobalScope); err != nil {
				return errors.Fmt("invocation: realm: %w", err)
			}

		case "instructions":
			if err := pbutil.ValidateInstructions(req.Invocation.GetInstructions()); err != nil {
				return errors.Fmt("invocation: instructions: %w", err)
			}

		case "is_source_spec_final":
			// Either true or false is OK for this first pass validation.
			// However, later we must validate that if the field is true,
			// it is not being set to false.

		case "extended_properties":
			if err := pbutil.ValidateInvocationExtendedProperties(req.Invocation.GetExtendedProperties()); err != nil {
				return errors.Fmt("invocation: extended_properties: %w", err)
			}

		case "tags":
			if err := pbutil.ValidateStringPairs(req.Invocation.GetTags()); err != nil {
				return errors.Fmt("invocation: tags: %w", err)
			}

		case "state":
			// If "state" is set, we only allow "FINALIZING" or "ACTIVE" state.
			// Setting to "FINALIZING" will trigger the finalization process.
			// Setting to "ACTIVE" is a no-op.
			if req.Invocation.State != pb.Invocation_FINALIZING && req.Invocation.State != pb.Invocation_ACTIVE {
				return errors.New("invocation: state: must be FINALIZING or ACTIVE")
			}

		default:
			return errors.Fmt("update_mask: unsupported path %q", path)
		}
	}
	return nil
}

func verifyUpdateWorkUnitPermissions(ctx context.Context, req *pb.UpdateWorkUnitRequest) error {
	rootInvocationID, workUnitID, err := pbutil.ParseWorkUnitName(req.WorkUnit.Name)
	if err != nil {
		return appstatus.BadRequest(errors.Fmt("name: %w", err))
	}

	token, err := extractUpdateToken(ctx)
	if err != nil {
		return err
	}
	wuID := workunits.ID{RootInvocationID: rootinvocations.ID(rootInvocationID), WorkUnitID: workUnitID}
	if err := validateWorkUnitUpdateToken(ctx, token, wuID); err != nil {
		return appstatus.Errorf(codes.PermissionDenied, "invalid update token")
	}
	return nil
}
