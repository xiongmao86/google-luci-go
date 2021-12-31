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
	"fmt"

	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/grpc/appstatus"

	apiv0pb "go.chromium.org/luci/cv/api/v0"
	"go.chromium.org/luci/cv/internal/acls"
	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/rpc/pagination"
	"go.chromium.org/luci/cv/internal/run"
)

const defaultPageSize = 32
const maxPageSize = 128

// SearchRuns implements RunsServer; it fetches multiple Runs given search criteria.
func (s *RunsServer) SearchRuns(ctx context.Context, req *apiv0pb.SearchRunsRequest) (resp *apiv0pb.SearchRunsResponse, err error) {
	defer func() { err = appstatus.GRPCifyAndLog(ctx, err) }()
	if err = checkCanUseAPI(ctx, "SearchRuns"); err != nil {
		return
	}
	if req.PageSize, err = pagination.ValidatePageSize(req, defaultPageSize, maxPageSize); err != nil {
		return nil, err
	}
	var pt *run.PageToken
	if s := req.GetPageToken(); s != "" {
		pt = &run.PageToken{}
		if err := pagination.DecryptPageToken(ctx, s, pt); err != nil {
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
	//var qb run.LoadingQueryBuilder
	var runs []*run.Run
	var nextPageToken *run.PageToken

	if gcs := pred.GetGerritChanges(); len(gcs) == 0 {
		qb := run.ProjectQueryBuilder{
			Project: pred.GetProject(),
			Limit:   req.GetPageSize(),
		}.PageToken(pt)
		runs, nextPageToken, err = qb.LoadRuns(ctx, acls.NewRunReadChecker())
	} else {
		// Use a CLQueryBuilder to fetch all Runs with the first CL. Because we
		// the query also includes the patchset and may include other CLs, this
		// query may return some Runs that don't match the query.
		eid, err := changelist.GobID(gcs[0].Host, gcs[0].Change)
		if err != nil {
			return nil, appstatus.Errorf(codes.InvalidArgument, "invalid Gerrit Change %v: %s", gcs[0], err)
		}
		// Look up CLID from External ID.
		// Note that this matches a CL but not specific patchset, so patchset has to be filtered separately.
		cl, err := eid.Load(ctx)
		if err != nil {
			return nil, appstatus.Errorf(codes.NotFound, "could not load CL %q: %s", eid, err)
		}
		qb := run.CLQueryBuilder{
			CLID:    cl.ID,
			Project: pred.GetProject(),
			Limit:   req.GetPageSize(),
		}.PageToken(pt)
		runs, nextPageToken, err = qb.LoadRuns(ctx, acls.NewRunReadChecker())
	}
	if err != nil {
		return nil, err
	}

	// Convert run.Runs to apiv0pb.Runs.
	var respRuns []*apiv0pb.Run
	for _, r := range runs {
		respRun, err := populateRunResponse(ctx, r)
		if err != nil {
			return nil, err
		}
		// In the case of querying by Gerrit Changes, the query by CL only does
		// part of the work; we also have to filter by Patchset and make sure
		// that the Run contains all queried CLs. This filter may mean the
		// number of Runs returned is less than page size even if there are
		// more Runs to fetch.
		if gcs := pred.GetGerritChanges(); len(gcs) == 0 {
			respRuns = append(respRuns, respRun)
		} else if containsAllGerritChanges(respRun, gcs) {
			respRuns = append(respRuns, respRun)
		}
	}

	encryptedNextPageToken, err := pagination.EncryptPageToken(ctx, nextPageToken)
	if err != nil {
		return nil, err
	}
	return &apiv0pb.SearchRunsResponse{
		Runs:          respRuns,
		NextPageToken: encryptedNextPageToken,
	}, nil
}

func containsAllGerritChanges(r *apiv0pb.Run, gcs []*apiv0pb.GerritChange) bool {
	allCLStrings := toStringSlice(r.Cls)
	queryCLStrings := toStringSlice(gcs)
	for _, qcl := range queryCLStrings {
		if !containsString(allCLStrings, qcl) {
			return false
		}
	}
	return true
}

func toStringSlice(gcs []*apiv0pb.GerritChange) []string {
	ret := make([]string, len(gcs))
	for i, gc := range gcs {
		ret[i] = fmt.Sprintf("%s/%d/%d", gc.Host, gc.Change, gc.Patchset)
	}
	return ret
}

func containsString(ss []string, q string) bool {
	for _, s := range ss {
		if q == s {
			return true
		}
	}
	return false
}
