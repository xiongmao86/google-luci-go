// Copyright 2023 The LUCI Authors.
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

package rpc

import (
	"context"
	"encoding/hex"
	"regexp"

	"go.chromium.org/luci/analysis/internal/changepoints/server"
	tvbr "go.chromium.org/luci/analysis/internal/changepoints/testvariantbranch"
	pb "go.chromium.org/luci/analysis/proto/v1"
	"go.chromium.org/luci/common/errors"
)

// NewTestVariantBranchesServer returns a new pb.TestVariantBranchesServer.
func NewTestVariantBranchesServer() pb.TestVariantBranchesServer {
	return &pb.DecoratedTestVariantBranches{
		// Currently, we only allow LUCI Analysis admins to use this API.
		// In the future, if this end point is used for the UI, we should
		// have proper ACL check.
		Prelude:  checkAllowedAdminPrelude,
		Service:  &testVariantBranchesServer{},
		Postlude: gRPCifyAndLogPostlude,
	}
}

// testVariantBranchesServer implements pb.TestVariantAnalysesServer.
type testVariantBranchesServer struct {
}

// Get fetches Spanner for test variant analysis.
func (*testVariantBranchesServer) Get(ctx context.Context, req *pb.GetTestVariantBranchRequest) (*pb.TestVariantBranch, error) {
	tvbk, err := validateGetTestVariantBranchRequest(req)
	if err != nil {
		return nil, invalidArgumentError(err)
	}
	return server.GetTestVariantBranch(ctx, tvbk)
}

func validateGetTestVariantBranchRequest(req *pb.GetTestVariantBranchRequest) (tvbr.TestVariantBranchKey, error) {
	pattern := `^project/([^/]+)/test/(.+)/variant/([a-z0-9]{16})/ref/([a-z0-9]{16})$`
	regex := regexp.MustCompile(pattern)
	matches := regex.FindStringSubmatch(req.Name)
	if len(matches) != 5 {
		return tvbr.TestVariantBranchKey{}, errors.Reason("name must be of format project/{PROJECT}/test/{TEST_ID}/variant/{VARIANT_HASH}/ref/{REF_HASH}").Err()
	}

	// Check ref hash.
	refHash, err := hex.DecodeString(matches[4])
	if err != nil {
		return tvbr.TestVariantBranchKey{}, errors.Reason("wrong format for refhash. It should be an encoded hex string").Err()
	}
	return tvbr.TestVariantBranchKey{
		Project:     matches[1],
		TestID:      matches[2],
		VariantHash: matches[3],
		RefHash:     tvbr.RefHash(refHash),
	}, nil
}
