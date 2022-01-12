// Copyright 2022 The LUCI Authors.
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

package resultdb

import (
	"context"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/resultdb/internal/pagination"
	"go.chromium.org/luci/resultdb/internal/variantrecords"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/realms"
	"go.chromium.org/luci/server/span"
	"google.golang.org/grpc/codes"
)

// ListVariants implements pb.ResultDBServer.
func (s *resultDBServer) ListVariants(ctx context.Context, in *pb.ListVariantsRequest) (res *pb.ListVariantsResponse, err error) {
	// Validate request.
	if err := validateListVariantsRequest(in); err != nil {
		return nil, appstatus.BadRequest(err)
	}

	// Check ACL.
	switch allowed, err := auth.HasPermission(ctx, permListTestResults, in.Realm, nil); {
	case err != nil:
		return nil, err
	case !allowed:
		return nil, appstatus.Errorf(codes.PermissionDenied, `caller does not have permission %s in realm %q`, permListTestResults, in.Realm)
	}

	in.PageSize = int32(pagination.AdjustPageSize(in.PageSize))
	return variantrecords.ListVariantRecord(span.Single(ctx), in)
}

// validateListVariantsRequest checks that the required fields are set,
// and that field values are valid. It also assgins the default page size if
// it's not set.
func validateListVariantsRequest(in *pb.ListVariantsRequest) error {
	if in.GetRealm() == "" {
		return errors.Reason("realm is required").Err()
	}
	if err := realms.ValidateRealmName(in.Realm, realms.GlobalScope); err != nil {
		return errors.Annotate(err, "realm").Err()
	}

	if in.GetTestId() == "" {
		return errors.Reason("test_id is required").Err()
	}

	if in.GetPageSize() < 0 {
		return errors.Reason("page_size, if specified, must be a positive integer").Err()
	}

	if err := pagination.ValidatePageSize(in.GetPageSize()); err != nil {
		return errors.Annotate(err, "page_size").Err()
	}

	return nil
}
