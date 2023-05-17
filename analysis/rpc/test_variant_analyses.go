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

	"go.chromium.org/luci/analysis/internal/changepoints/server"
	"go.chromium.org/luci/analysis/internal/perms"
	pb "go.chromium.org/luci/analysis/proto/v1"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/resultdb/rdbperms"
)

// NewTestVariantAnalysesServer returns a new pb.TestVariantAnalysesServer.
func NewTestVariantAnalysesServer() pb.TestVariantAnalysesServer {
	return &pb.DecoratedTestVariantAnalyses{
		Service:  &testVariantAnalysesServer{},
		Postlude: gRPCifyAndLogPostlude,
	}
}

// testVariantAnalysesServer implements pb.TestVariantAnalysesServer.
type testVariantAnalysesServer struct {
}

// Get fetches Spanner for test variant analysis.
func (*testVariantAnalysesServer) Get(ctx context.Context, req *pb.GetTestVariantAnalysisRequest) (*pb.TestVariantAnalysis, error) {
	if err := validateGetTestVariantAnalysisRequest(req); err != nil {
		return nil, invalidArgumentError(err)
	}
	if _, err := perms.QueryRealmsNonEmpty(ctx, req.Project, nil, rdbperms.PermListTestResults); err != nil {
		return nil, err
	}
	return server.GetTestVariantAnalysis(ctx, req)
}

func validateGetTestVariantAnalysisRequest(req *pb.GetTestVariantAnalysisRequest) error {
	if req.Project == "" {
		return errors.Reason("project should not be empty").Err()
	}
	if req.TestId == "" {
		return errors.Reason("test id should not be empty").Err()
	}
	if req.VariantHash == "" {
		return errors.Reason("variant hash should not be empty").Err()
	}
	if req.RefHash == "" {
		return errors.Reason("ref hash should not be empty").Err()
	}
	return nil
}
