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
	"fmt"
	"net/http"

	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/redisconn"
	"go.chromium.org/luci/server/router"
	"go.chromium.org/luci/server/templates"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/rpc/admin"
	adminpb "go.chromium.org/luci/cv/internal/rpc/admin/api"
)

func recentsPage(c *router.Context) {
	project := c.Params.ByName("Project")

	if project == "" {
		http.Redirect(c.Writer, c.Request, c.HandlerPath+"/infra", http.StatusFound)
		return
	}
	pageToken := c.Request.Form.Get("page")
	if pageToken == "NULL" {
		pageToken = ""
	}

	// TODO(crbug/1233963): check if user has permission to search this specific project.

	adminServer := &admin.AdminServer{}
	resp, err := adminServer.SearchRuns(c.Context, &adminpb.SearchRunsRequest{Project: project, PageToken: pageToken})
	if err != nil {
		errPage(c, err)
		return
	}
	logging.Debugf(c.Context, "%d runs retrieved", len(resp.Runs))

	var prev, next string
	conn, err := redisconn.Get(c.Context)
	if err != nil {
		if common.IsDev(c.Context) {
			logging.Warningf(c.Context, "Could not connect to Redis, paging disabled. %s", err.Error())
		} else {
			errPage(c, err)
			return
		}
	} else {
		defer conn.Close()
		if pageToken != "" {
			val, err := conn.Do("GET", pageTokenRedisKey(pageToken))
			if err != nil {
				errPage(c, err)
				return
			}
			prev = val.(string)
		}
		if resp.NextPageToken != "" {
			next = resp.NextPageToken
			if pageToken == "" {
				pageToken = "NULL"
			}
			// Keep the previous token for 24 hours.
			_, err = conn.Do("SET", pageTokenRedisKey(next), pageToken, 24*60*60)
			if err != nil {
				errPage(c, err)
				return
			}
		}
	}

	templates.MustRender(c.Context, c.Writer, "pages/recent_runs.html", map[string]interface{}{
		"Runs":    resp.Runs,
		"Prev":    prev,
		"Next":    next,
		"Project": project,
	})
}

func pageTokenRedisKey(token string) string {
	return fmt.Sprintf("page-token-%s", token)
}
