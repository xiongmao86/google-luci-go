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
	"go.chromium.org/luci/server/router"
	"go.chromium.org/luci/server/templates"

	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/cv/internal/admin"
	adminpb "go.chromium.org/luci/cv/internal/admin/api"
)

func recentsPage(c *router.Context) {
	project := c.Params.ByName("Project")
	// TODO(): Remove once cross-project run search is implemented.
	if project == "" {
		project = "infra"
	}

	// TODO(): Accept a cursor argument (grpc page token)

	// TODO(): Ensure user has rights to see this information (or confirm that SearchRuns below does this for us.)
	adminServer := &admin.AdminServer{}
	resp, err := adminServer.SearchRuns(c.Context, &adminpb.SearchRunsRequest{Project: project})
	if err != nil {
		// TODO(): Use a proper error template
		logging.Errorf(c.Context, "Error: %s", err)
		templates.MustRender(c.Context, c.Writer, "pages/error.html", map[string]interface{}{
			"Error": err,
		})
		return
	}
	logging.Debugf(c.Context, "%d runs retrieved", len(resp.Runs))
	// TODO(): optionally populate next and previous (). Use memcache to get the previous cursor based on the current cursor.
	// and get the next cursor from the grpc.
	// TODO(): save the current cursor as the previous for the next cursor (Save "NULL" if current is empty but next is not.)
	templates.MustRender(c.Context, c.Writer, "pages/recent_runs.html", map[string]interface{}{"Runs": resp.Runs})
}
