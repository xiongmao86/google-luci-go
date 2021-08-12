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
	"strings"

	"go.chromium.org/luci/server/router"
	"go.chromium.org/luci/server/templates"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/rpc/admin"
	adminpb "go.chromium.org/luci/cv/internal/rpc/admin/api"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"
)

func runDetails(c *router.Context) {
	rId := fmt.Sprintf("%s/%s", c.Params.ByName("Project"), c.Params.ByName("Run"))

	// TODO(crbug/1233963): check if user has access to this specific Run.

	adminServer := &admin.AdminServer{}
	r, err := adminServer.GetRun(c.Context, &adminpb.GetRunRequest{Run: rId})
	if err != nil {
		errPage(c, err)
		return
	}

	logEntries, err := run.LoadRunLogEntries(c.Context, common.RunID(r.Id))
	if err != nil {
		errPage(c, err)
		return
	}

	// Map each tryjobsUpdated log to the state of all tryjobs in the run at
	// the moment of applying the log's updates.
	// We need to process this here before reversing it for display purposes to
	// apply the updates cronologically.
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
		errPage(c, err)
		return
	}

	templates.MustRender(c.Context, c.Writer, "pages/run_details.html", templates.Args{
		"Run":           r,
		"Logs":          logEntries,
		"Cls":           cls,
		"Now":           startTime(c.Context),
		"TJProgression": tjsPerLog,
	})
}

// uiTryjob is fed to the template to draw tryjob chips.
type uiTryjob struct {
	Link, Class, Display string
}

func makeUITryjob(t *run.Tryjob) *uiTryjob {
	return &uiTryjob{
		Link:    tryjobLink(t),
		Class:   toCSSClass(t),
		Display: t.Definition.GetBuildbucket().Builder.Builder,
	}
}

// toCSSClass returns a css class for styling a tryjob chip based on its
// status and its result's status.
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

// updateTryjobs updates the original list of tryjobs with the delta
// by matching their definitions.
func updateTryjobs(original, delta []*run.Tryjob) []*run.Tryjob {

	switch {
	case original == nil && delta == nil:
		return make([]*run.Tryjob, 0)
	case original == nil:
		return delta
	case delta == nil:
		return original
	}

	m := make(map[string]*run.Tryjob, len(original))
	for _, tj := range original {
		m[tj.Definition.String()] = tj
	}
	for _, tj := range delta {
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

// tryjobLink naively converts an external id into a link.
func tryjobLink(r *run.Tryjob) string {
	parts := strings.SplitN(r.ExternalId, "/", 3)
	backend, host, location := parts[0], parts[1], parts[2]
	if backend != "buildbucket" {
		panic("Only buildbucket tryjobs are supported.")
	}
	return fmt.Sprintf("https://%s/build/%s", host, location)
}

func logTypeString(rle *run.LogEntry) (string, error) {
	if rle.GetTryjobsRequirementUpdated() != nil {
		return "Tryjob Requirements Updated", nil
	}
	if rle.GetConfigChanged() != nil {
		return "Config Changed", nil
	}
	if rle.GetStarted() != nil {
		return "Started", nil
	}
	if rle.GetCreated() != nil {
		return "Created", nil
	}
	return "", fmt.Errorf("unknown kind of LogEntry")
}

// groupTryjobsByStatus puts tryjobs in the list into separate lists by status.
func groupTryjobsByStatus(tjs []*run.Tryjob) map[string][]*run.Tryjob {
	ret := map[string][]*run.Tryjob{}
	for _, t := range tjs {
		k := strings.Title(strings.ToLower(t.Status.String()))
		l, ok := ret[k]
		if !ok {
			l = make([]*run.Tryjob, 0)
		}
		ret[k] = append(l, t)
	}
	return ret
}
