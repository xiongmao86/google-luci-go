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

package userhtml

import (
	"context"
	"html/template"
	"net/url"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/router"
	"go.chromium.org/luci/server/templates"

	"go.chromium.org/luci/cv/internal/acls"
	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/rpc/pagination"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/runquery"
)

// runsPerPage is the number of runs displayed per page in the UI
const runsPerPage = 25

func recentsPage(c *router.Context) {
	filter, token, err := parseParams(c)
	if err != nil {
		errPage(c, err)
		return
	}

	runs, nextToken, err := searchNRuns(c.Request.Context(), filter, token, runsPerPage)
	if err != nil {
		errPage(c, err)
		return
	}
	runsWithCLs, err := resolveRunsCLs(c.Request.Context(), runs)
	if err != nil {
		errPage(c, err)
		return
	}

	nextURL, err := computeNextURL(c.Request.Context(), filter, nextToken)
	if err != nil {
		errPage(c, err)
		return
	}

	templates.MustRender(c.Request.Context(), c.Writer, "pages/recent_runs.html", map[string]any{
		"Runs":    runsWithCLs,
		"Project": filter.project,
		"NextURL": nextURL,
		"Now":     startTime(c.Request.Context()),
	})
}

func computeNextURL(ctx context.Context, filter *filter, token *runquery.PageToken) (template.URL, error) {
	params := url.Values{}
	if filter.status != run.Status_STATUS_UNSPECIFIED {
		params.Add("status", filter.status.String())
	}
	if filter.mode != "" {
		params.Add("mode", string(filter.mode))
	}

	if token != nil {
		tokenStr, err := pagination.EncryptPageToken(ctx, token)
		if err != nil {
			// Log but don't return to the user entire error to avoid any accidental
			// leakage.
			logging.Warningf(ctx, "failed to encrypt token: %s", err)
			return "", status.Error(codes.InvalidArgument, "failed to encrypt token")
		}
		params.Add("page", tokenStr)
	}
	if len(params) == 0 {
		return "", nil
	}
	return template.URL("?" + params.Encode()), nil
}

func parseParams(c *router.Context) (*filter, *runquery.PageToken, error) {
	ctx := c.Request.Context()
	if err := c.Request.ParseForm(); err != nil {
		return nil, nil, status.Errorf(codes.InvalidArgument, "failed to parse form %s", err)
	}

	f := &filter{}
	f.project = c.Params.ByName("Project")
	s := c.Request.Form.Get("status")
	switch val, ok := run.Status_value[strings.ToUpper(s)]; {
	case s == "":
	case ok:
		f.status = run.Status(val)
	default:
		return nil, nil, status.Errorf(codes.InvalidArgument, "invalid Run status %q", s)
	}
	f.mode = run.Mode(c.Request.Form.Get("mode"))

	var pageToken *runquery.PageToken

	if tokenStr := strings.TrimSpace(c.Request.Form.Get("page")); tokenStr != "" {
		pageToken = &runquery.PageToken{}
		if err := pagination.DecryptPageToken(ctx, tokenStr, pageToken); err != nil {
			// Log but don't return to the user entire error to avoid any accidental
			// leakage.
			logging.Warningf(ctx, "bad page token: %s", err)
			return nil, nil, status.Error(codes.InvalidArgument, "bad page token")
		}
	}

	return f, pageToken, nil
}

type filter struct {
	project string
	status  run.Status
	mode    run.Mode
}

func (f *filter) match(r *run.Run) bool {
	switch {
	case f.project != "" && r.ID.LUCIProject() != f.project:
		return false
	case f.status != run.Status_STATUS_UNSPECIFIED && r.Status != f.status:
		return false
	case f.mode != "" && r.Mode != f.mode:
		return false
	}
	return true
}

// search for n runs that matches the filter starting from the token.
//
// Keep paging the underlying database until n runs are found or the query has
// exhausted all the runs.
func searchNRuns(ctx context.Context, f *filter, token *runquery.PageToken, n int) (runs []*run.Run, next *runquery.PageToken, err error) {
	if f.project != "" {
		switch ok, err := acls.CheckProjectAccess(ctx, f.project); {
		case err != nil:
			return nil, nil, err
		case !ok:
			// Return NotFound error in the case of access denied.
			//
			// Rationale: the caller shouldn't be able to distinguish between
			// project not existing and not having access to the project, because
			// it may leak the existence of the project.
			return nil, nil, status.Errorf(codes.NotFound, "Project %q not found", f.project)
		}
	}
	if n <= 0 {
		return nil, nil, status.Errorf(codes.InvalidArgument, "expecting searching >0 of runs, got: %d", n)
	}
	for {
		var qb interface {
			LoadRuns(context.Context, ...run.LoadRunChecker) ([]*run.Run, *runquery.PageToken, error)
		}
		if f.project == "" {
			qb = runquery.RecentQueryBuilder{
				Limit:              int32(n),
				CheckProjectAccess: acls.CheckProjectAccess,
				Status:             f.status,
			}.PageToken(token)
		} else {
			qb = runquery.ProjectQueryBuilder{
				Project: f.project,
				Limit:   int32(n),
				Status:  f.status,
			}.PageToken(token)
		}

		candidates, nextToken, err := qb.LoadRuns(ctx, acls.NewRunReadChecker())
		if err != nil {
			return nil, nil, status.Errorf(codes.Internal, "failed to load runs %s", err)
		}
		logging.Debugf(ctx, "%d runs retrieved", len(candidates))
		for _, r := range candidates {
			if f.match(r) {
				runs = append(runs, r)
			}
			if len(runs) == n {
				break
			}
		}
		switch {
		case nextToken == nil:
			return runs, nil, nil
		case len(runs) == n:
			// synthesis the next token
			nextToken = &runquery.PageToken{
				Run: string(runs[len(runs)-1].ID),
			}
			return runs, nextToken, nil
		default:
			token = nextToken
		}
	}
}

func resolveRunsCLs(ctx context.Context, runs []*run.Run) ([]runWithExternalCLs, error) {
	cls := make(map[common.CLID]*changelist.CL, len(runs))
	for _, r := range runs {
		for _, clid := range r.CLs {
			if cls[clid] == nil {
				cls[clid] = &changelist.CL{ID: clid}
			}
		}
	}
	if _, err := changelist.LoadCLsMap(ctx, cls); err != nil {
		return nil, err
	}

	out := make([]runWithExternalCLs, len(runs))
	for i, r := range runs {
		out[i].Run = r
		out[i].ExternalCLs = make([]changelist.ExternalID, len(r.CLs))
		for j, clid := range r.CLs {
			out[i].ExternalCLs[j] = cls[clid].ExternalID
		}
	}
	return out, nil
}

type runWithExternalCLs struct {
	*run.Run
	ExternalCLs []changelist.ExternalID
}
