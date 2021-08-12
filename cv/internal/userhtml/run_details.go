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
	"sort"

	"go.chromium.org/luci/server/router"
	"go.chromium.org/luci/server/templates"

	"go.chromium.org/luci/cv/internal/admin"
	adminpb "go.chromium.org/luci/cv/internal/admin/api"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"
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

	tjsPerLog := make(map[string][]*run.Tryjob)
	tjs := make([]*run.Tryjob, 0)
	for _, le := range logEntries {
		letu := le.GetTryjobsUpdated()
		if letu != nil {
			tjs = updateTryjobs(tjs, letu.Tryjobs)
			tjsPerLog[letu.String()] = tjs[:]
		}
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
		"Run":           r,
		"Logs":          logEntries,
		"Cls":           cls,
		"Now":           startTime(c.Context),
		"TJProgression": tjsPerLog,
	})
}

type uiTryjob struct {
	Link, Class, Display string
}

func toCSSClass(t *run.Tryjob) string {
	s := t.Status
	rs := t.Result

	switch {
	case s == tryjob.Status_PENDING:
		return "not-started"
	case s == tryjob.Status_CANCELLED:
		return "cancelled"
	case s == tryjob.Status_TRIGGERED || s == tryjob.Status_ENDED:
		if rs == nil || rs.Status == tryjob.Result_UNKNOWN || rs.Status ==
			tryjob.Result_RESULT_STATUS_UNSPECIFIED {
			return "running"
		}
		if rs.Status == tryjob.Result_SUCCEEDED {
			return "passed"
		}
		return "failed"
	}
	return "unexpected"
}

// updateTryjobs updates the given first list of tryjobs with the second
// by matching their definitions.
func updateTryjobs(a, b []*run.Tryjob) []*run.Tryjob {
	switch {
	case a == nil && b == nil:
		return make([]*run.Tryjob, 0)
	case a == nil:
		return b
	case b == nil:
		return a
	}
	m := make(map[string]*run.Tryjob, len(a))
	for _, tj := range a {
		m[tj.Definition.String()] = tj
	}
	for _, tj := range b {
		m[tj.Definition.String()] = tj
	}
	ret := make([]*run.Tryjob, 0, len(m))
	for _, tj := range m {
		ret = append(ret, tj)
	}
	sort.Slice(ret, func(i, j int) bool {
		return ret[i].Definition.String() < ret[j].Definition.String()
	})
	return ret
}
