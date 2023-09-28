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

	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/grpc/appstatus"

	apiv0pb "go.chromium.org/luci/cv/api/v0"
	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/run"
)

// GetCLRunInfo implements GerritIntegrationServer; it returns ongoing Run information related to the given CL.
func (g *GerritIntegrationServer) GetCLRunInfo(ctx context.Context, req *apiv0pb.GetCLRunInfoRequest) (resp *apiv0pb.GetCLRunInfoResponse, err error) {
	defer func() { err = appstatus.GRPCifyAndLog(ctx, err) }()
	// TODO(crbug.com/1486976): Extend check to allow all requests from Gerrit.
	if err := checkCanUseAPI(ctx, "GetCLRunInfo"); err != nil {
		return nil, err
	}

	gc := req.GetGerritChange()
	eid, err := changelist.GobID(gc.GetHost(), gc.GetChange())
	if err != nil {
		return nil, appstatus.Errorf(codes.InvalidArgument, "invalid GerritChange %v: %s", gc, err)
	}

	cl, err := eid.Load(ctx)
	if err != nil {
		return nil, err
	}

	if cl == nil {
		return nil, appstatus.Errorf(codes.NotFound, "change %s not found", eid)
	}

	qb := run.CLQueryBuilder{CLID: cl.ID}
	runs, _, err := qb.LoadRuns(ctx)
	if err != nil {
		return nil, err
	}

	respRunInfo := populateRunInfo(ctx, filterOngoingRuns(runs))

	depChangeInfos, err := queryDepChangeInfos(ctx, cl)
	if err != nil {
		return nil, err
	}

	return &apiv0pb.GetCLRunInfoResponse{
		// TODO(crbug.com/1486976): Split RunInfo into RunsAsOrigin and RunsAsDep.
		RunsAsOrigin:   respRunInfo,
		RunsAsDep:      respRunInfo,
		DepChangeInfos: depChangeInfos,
	}, nil
}

// queryDepChangeInfos queries for dependent CLs.
func queryDepChangeInfos(ctx context.Context, cl *changelist.CL) ([]*apiv0pb.GetCLRunInfoResponse_DepChangeInfo, error) {
	infos := []*apiv0pb.GetCLRunInfoResponse_DepChangeInfo{}
	for _, dep := range cl.Snapshot.Deps {
		depClid := common.CLID(dep.Clid)
		qb := run.CLQueryBuilder{CLID: depClid}
		runs, _, err := qb.LoadRuns(ctx)
		if err != nil {
			return nil, err
		}

		depCl := &changelist.CL{ID: depClid}
		err = datastore.Get(ctx, depCl)
		if err != nil {
			return nil, err
		}

		gerrit := depCl.Snapshot.GetGerrit()
		if gerrit == nil {
			return nil, appstatus.Errorf(codes.Internal, "Dep CL %d has non-Gerrit snapshot", depClid)
		}

		infos = append(infos, &apiv0pb.GetCLRunInfoResponse_DepChangeInfo{
			GerritChange: &apiv0pb.GerritChange{
				Host:     gerrit.Host,
				Change:   gerrit.Info.Number,
				Patchset: depCl.Snapshot.Patchset,
			},
			Runs:        populateRunInfo(ctx, filterOngoingRuns(runs)),
			ChangeOwner: gerrit.Info.Owner.Email,
		})
	}

	return infos, nil
}

// filterOngoingRuns filters out ended runs.
func filterOngoingRuns(runs []*run.Run) []*run.Run {
	ongoingRuns := []*run.Run{}
	for _, r := range runs {
		if !run.IsEnded(r.Status) {
			ongoingRuns = append(ongoingRuns, r)
		}
	}
	return ongoingRuns
}
