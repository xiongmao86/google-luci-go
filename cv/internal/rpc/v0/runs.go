// Copyright 2021 The LUCI Authors.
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

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/sync/parallel"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/server/auth"

	apiv0pb "go.chromium.org/luci/cv/api/v0"
	"go.chromium.org/luci/cv/internal/acls"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/rpc/pagination"
	"go.chromium.org/luci/cv/internal/rpc/versioning"
	"go.chromium.org/luci/cv/internal/run"
)

const allowGroup = "service-luci-change-verifier-v0-api-users"

// checkCanUseAPI ensures that calling user is granted permission to use
// unstable v0 API.
func checkCanUseAPI(ctx context.Context, name string) error {
	switch yes, err := auth.IsMember(ctx, allowGroup); {
	case err != nil:
		return appstatus.Errorf(codes.Internal, "failed to check ACL")
	case !yes:
		return appstatus.Errorf(codes.PermissionDenied, "not a member of %s", allowGroup)
	default:
		logging.Debugf(ctx, "%s is calling %s", auth.CurrentIdentity(ctx), name)
		return nil
	}
}

// RunsServer implements rpc v0 APIs.
type RunsServer struct {
	apiv0pb.UnimplementedRunsServer
}

// GetRun implements apiv0pb.RunsServer.
func (s *RunsServer) GetRun(ctx context.Context, req *apiv0pb.GetRunRequest) (resp *apiv0pb.Run, err error) {
	defer func() { err = appstatus.GRPCifyAndLog(ctx, err) }()
	if err = checkCanUseAPI(ctx, "Runs.GetRun"); err != nil {
		return
	}

	id, err := toInternalRunID(req.GetId())
	if err != nil {
		return nil, err
	}

	r, err := run.LoadRun(ctx, id, acls.NewRunReadChecker())
	if err != nil {
		return nil, err
	}

	resp, err = populateRunResponse(ctx, r)
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// populateRunResponse constructs and populates a apiv0pb.Run to use in a response.
func populateRunResponse(ctx context.Context, r *run.Run) (resp *apiv0pb.Run, err error) {
	rcls, err := run.LoadRunCLs(ctx, r.ID, r.CLs)
	if err != nil {
		return nil, err
	}
	gcls := make([]*apiv0pb.GerritChange, len(rcls))
	sCLSet := common.MakeCLIDsSet(r.Submission.GetSubmittedCls()...)
	fCLSet := common.MakeCLIDsSet(r.Submission.GetFailedCls()...)
	sCLIndexes := make([]int32, 0, len(fCLSet))
	fCLIndexes := make([]int32, 0, len(sCLSet))

	for i, rcl := range rcls {
		host, change, err := rcl.ExternalID.ParseGobID()
		switch {
		case err != nil:
			// As of Sep 2, 2021, CV works only with Gerrit (GoB) CL.
			panic(errors.Annotate(err, "ParseGobID").Err())
		case sCLSet.Has(rcl.ID):
			sCLIndexes = append(sCLIndexes, int32(i))
		case fCLSet.Has(rcl.ID):
			fCLIndexes = append(fCLIndexes, int32(i))
		}
		gcls[i] = &apiv0pb.GerritChange{
			Host:     host,
			Change:   change,
			Patchset: rcl.Detail.GetPatchset(),
		}
	}

	tryjobs := make([]*apiv0pb.Tryjob, len(r.Tryjobs.GetTryjobs()))
	for i, tj := range r.Tryjobs.GetTryjobs() {
		tryjobs[i] = &apiv0pb.Tryjob{
			Status: versioning.TryjobStatusV0(tj.Status),
		}
		if result := tj.GetResult(); result != nil {
			tryjobs[i].Result = &apiv0pb.Tryjob_Result{
				Status: versioning.TryjobResultStatusV0(result.Status),
			}
			if bb := result.GetBuildbucket(); bb != nil {
				tryjobs[i].Result.Backend = &apiv0pb.Tryjob_Result_Buildbucket_{
					Buildbucket: &apiv0pb.Tryjob_Result_Buildbucket{Id: bb.Id},
				}
			}
		}
	}

	var submission *apiv0pb.Run_Submission
	if len(sCLIndexes) > 0 || len(fCLIndexes) > 0 {
		submission = &apiv0pb.Run_Submission{
			SubmittedClIndexes: sCLIndexes,
			FailedClIndexes:    fCLIndexes,
		}
	}

	return &apiv0pb.Run{
		Id:         r.ID.PublicID(),
		Eversion:   int64(r.EVersion),
		Status:     versioning.RunStatusV0(r.Status),
		Mode:       string(r.Mode),
		CreateTime: common.Time2PBNillable(r.CreateTime),
		StartTime:  common.Time2PBNillable(r.StartTime),
		UpdateTime: common.Time2PBNillable(r.UpdateTime),
		EndTime:    common.Time2PBNillable(r.EndTime),
		Owner:      string(r.Owner),
		Cls:        gcls,
		Tryjobs:    tryjobs,
		Submission: submission,
	}, nil
}

func toInternalRunID(id string) (common.RunID, error) {
	if id == "" {
		return "", appstatus.Errorf(codes.InvalidArgument, "Run ID is required")
	}
	internalID, err := common.FromPublicRunID(id)
	if err != nil {
		return "", appstatus.Errorf(codes.InvalidArgument, err.Error())
	}
	return internalID, nil
}

func (s *RunsServer) SearchRuns(ctx context.Context, req *apiv0pb.SearchRunsRequest) (resp *apiv0pb.SearchRunsResponse, err error) {
	defer func() { err = appstatus.GRPCifyAndLog(ctx, err) }()
	if err = checkCanUseAPI(ctx, "SearchRuns"); err != nil {
		return
	}
	if req.PageSize, err = pagination.ValidatePageSize(req, 32, 128); err != nil {
		return nil, err
	}
	var pt *run.PageToken
	if s := req.GetPageToken(); s != "" {
		pt = &run.PageToken{}
		if err := pagination.DecryptPageToken(ctx, req.GetPageToken(), pt); err != nil {
			return nil, err
		}
	}

	if req.GetPredicate() == nil {
		return nil, appstatus.Errorf(codes.InvalidArgument, "Predicate is required")
	}
	pred := req.GetPredicate()
	if pred.GetProject() == "" {
		return nil, appstatus.Errorf(codes.InvalidArgument, "Project is required")
	}

	// TODO(qyearsley): Implement query by Gerrit changes.
	// This will involve getting RunCLs from external IDs (Lookup) and either
	// adding a new function to run/query.go or looking up by one CL then
	// filtering.
	if len(pred.GetGerritChanges()) != 0 {
		return nil, appstatus.Errorf(codes.InvalidArgument, "Query by GerritChanges not yet implemented")
	}

	runKeys, err := searchRunsByProject(ctx, req, pt)
	if err != nil {
		return nil, err
	}

	// Fetch individual Runs in parallel.
	runs := make([]*apiv0pb.Run, len(runKeys))
	errs := parallel.WorkPool(min(len(runKeys), 16), func(work chan<- func() error) {
		for i, key := range runKeys {
			i, key := i, key
			work <- func() (err error) {
				r, err := run.LoadRun(ctx, common.RunID(key.StringID()))
				if err != nil {
					return err
				}
				runs[i], err = populateRunResponse(ctx, r)
				return err
			}
		}
	})
	if errs != nil {
		return nil, common.MostSevereError(errs)
	}

	resp = &apiv0pb.SearchRunsResponse{Runs: runs}

	// Set next page token if it appears that there may be more Runs.
	if l := len(runKeys); int32(l) == req.GetPageSize() {
		resp.NextPageToken, err = pagination.EncryptPageToken(ctx, &run.PageToken{Run: runKeys[l-1].StringID()})
		if err != nil {
			return nil, err
		}
	}
	return resp, nil
}

// searchRunsByProject returns Run IDs as Datastore keys, using LUCI Project to
// limit results.
func searchRunsByProject(ctx context.Context, req *apiv0pb.SearchRunsRequest, pt *run.PageToken) ([]*datastore.Key, error) {
	qb := run.ProjectQueryBuilder{
		Project: req.Predicate.GetProject(),
		Limit:   req.GetPageSize(),
	}.PageToken(pt)
	return qb.GetAllRunKeys(ctx)
}

func min(i, j int) int {
	if i < j {
		return i
	}
	return j
}
