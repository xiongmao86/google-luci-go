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

	"go.chromium.org/luci/common/sync/parallel"
	apiv0pb "go.chromium.org/luci/cv/api/v0"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/run"
)

// GerritIntegrationServer implements the v0 API.
type GerritIntegrationServer struct {
	apiv0pb.UnimplementedGerritIntegrationServer
}

// populateRuns converts run.Runs to apiv0pb.Runs for the response.
//
// This includes fetching and populating extra information, including RunCLs
// and Tryjobs, to fill in details in each apiv0pb.Run.
func populateRunInfo(ctx context.Context, runs []*run.Run) ([]*apiv0pb.GetCLRunInfoResponse_RunInfo, error) {
	respRuns := make([]*apiv0pb.GetCLRunInfoResponse_RunInfo, len(runs))
	errs := parallel.WorkPool(min(len(runs), 16), func(work chan<- func() error) {
		for i, r := range runs {
			i, r := i, r
			work <- func() (err error) {
				respRuns[i], err = populateRunInfoResponse(ctx, r)
				return err
			}
		}
	})
	return respRuns, common.MostSevereError(errs)
}

// populateRunResponse constructs and populates a apiv0pb.Run to use in a response.
func populateRunInfoResponse(ctx context.Context, r *run.Run) (resp *apiv0pb.GetCLRunInfoResponse_RunInfo, err error) {
	// TODO(gavinmak): Implement.
	return &apiv0pb.GetCLRunInfoResponse_RunInfo{
		Id:           r.ID.PublicID(), // STRING FORMATTING
		CreateTime:   common.Time2PBNillable(r.CreateTime),
		StartTime:    common.Time2PBNillable(r.StartTime),
		OriginChange: nil,
		Mode:         string(r.Mode),
	}, nil
}
