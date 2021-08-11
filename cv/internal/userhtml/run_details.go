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
	"strings"

	"go.chromium.org/luci/server/router"
	"go.chromium.org/luci/server/templates"

	"go.chromium.org/luci/cv/internal/admin"
	adminpb "go.chromium.org/luci/cv/internal/admin/api"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/run"
)

func runDetails(c *router.Context) {
	rId := fmt.Sprintf("%s/%s", c.Params.ByName("Project"), c.Params.ByName("Run"))
	adminServer := &admin.AdminServer{}
	r, err := adminServer.GetRun(c.Context, &adminpb.GetRunRequest{Run: rId})
	if err != nil {
		panic(err)
	}

	logEntries, err := run.LoadRunLogEntries(c.Context, common.RunID(r.Id))
	if err != nil {
		panic(err)
	}

	// Reverse entries to get the most recent at the top of the list.
	nEntries := len(logEntries)
	for i := 0; i < nEntries/2; i++ {
		logEntries[i], logEntries[nEntries-1-i] = logEntries[nEntries-1-i], logEntries[i]
	}

	cls, err := run.LoadRunCLs(c.Context, common.RunID(r.Id), common.MakeCLIDs(r.Cls...))
	if err != nil {
		panic(err)
	}

	templates.MustRender(c.Context, c.Writer, "pages/run_details.html", templates.Args{
		"Run":  r,
		"Logs": logEntries,
		"Cls":  cls,
		"Now":  startTime(c.Context),
	})
}

type uiTryjob struct {
	Link, Class, Display string
}

func toCSSClass(s string) string {
	s = strings.ReplaceAll(s, "_", "-")
	return strings.ToLower(s)
}
