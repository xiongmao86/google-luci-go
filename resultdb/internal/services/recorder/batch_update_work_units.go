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
	"go.chromium.org/luci/grpc/appstatus"

	"go.chromium.org/luci/resultdb/internal/config"
	"go.chromium.org/luci/resultdb/internal/workunits"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
)

// BatchUpdateWorkUnits implements pb.RecorderServer.
func (s *recorderServer) BatchUpdateWorkUnits(ctx context.Context, in *pb.BatchUpdateWorkUnitsRequest) (*pb.BatchUpdateWorkUnitsResponse, error) {
	if err := verifyBatchUpdateWorkUnitsPermissions(ctx, in); err != nil {
		return nil, err
	}
	cfg, err := config.Service(ctx)
	if err != nil {
		return nil, err
	}
	if err := validateBatchUpdateWorkUnitsRequest(ctx, in, cfg); err != nil {
		return nil, appstatus.BadRequest(err)
	}

	return nil, appstatus.Error(codes.Unimplemented, "not yet implemented")
}

func validateBatchUpdateWorkUnitsRequest(ctx context.Context, in *pb.BatchUpdateWorkUnitsRequest, cfg *config.CompiledServiceConfig) error {
	// Work unit name already been validated in verifyBatchUpdateWorkUnitsPermissions.
	for i, r := range in.Requests {
		if err := validateUpdateWorkUnitRequest(ctx, r, cfg); err != nil {
			return errors.Fmt("requests[%d]: %w", i, err)
		}
	}
	return nil
}

func verifyBatchUpdateWorkUnitsPermissions(ctx context.Context, in *pb.BatchUpdateWorkUnitsRequest) error {
	// Only perform minimal validation necessary to verify permissions. Full validation
	// will be performed in validateBatchUpdateWorkUnitsRequest.

	// For denial of service reasons, drop large requests early.
	if err := pbutil.ValidateBatchRequestCountAndSize(in.Requests); err != nil {
		return appstatus.BadRequest(errors.Fmt("requests: %w", err))
	}
	ids := make([]workunits.ID, len(in.Requests))
	for i, r := range in.Requests {
		if r.WorkUnit == nil {
			return appstatus.BadRequest(errors.Fmt("requests[%d]: work_unit: unspecified", i))
		}
		id, err := workunits.ParseName(r.WorkUnit.Name)
		if err != nil {
			return appstatus.BadRequest(errors.Fmt("requests[%d]: work_unit: name: %w", i, err))
		}
		ids[i] = id
	}
	token, err := extractUpdateToken(ctx)
	if err != nil {
		return err
	}
	// Ensure the requests are ones we could authorise with a single update
	// token.
	state, err := validateSameUpdateTokenState(ids)
	if err != nil {
		return appstatus.BadRequest(err)
	}
	if err := validateWorkUnitUpdateTokenForState(ctx, token, state); err != nil {
		return err // PermissionDenied appstatus error.
	}
	return nil
}
