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

package triager

import (
	"context"
	"sort"

	"go.chromium.org/luci/cv/internal/prjmanager/prjpb"
)

// stageTriggerCLDeps creates TriggeringCLsTasks(s) for CLs that shoul propagate
// its CQ votes to its deps.
func stageTriggerCLDeps(ctx context.Context, cls map[int64]*clInfo) []*prjpb.TriggeringCLDeps {
	if len(cls) == 0 {
		return nil
	}
	clsToTriggerCLDeps := make(map[int64]*clInfo, len(cls))
	for _, clid := range computeSortedCLIDs(cls) {
		info := cls[clid]
		if canTriggerCLDeps(clid, cls) {
			clsToTriggerCLDeps[clid] = info
		}
	}
	// schedule new tasks for the top most CLs only.
	for _, ci := range clsToTriggerCLDeps {
		if ci == nil {
			continue
		}
		// Prevent TriggeringCLDeps{} from being newly scheduled for any of
		// the deps.
		for _, dep := range ci.pcl.GetDeps() {
			switch _, ok := cls[dep.GetClid()]; {
			case !ok:
				continue
			default:
				clsToTriggerCLDeps[dep.GetClid()] = nil
			}
		}
	}
	var ret []*prjpb.TriggeringCLDeps
	for clid, ci := range clsToTriggerCLDeps {
		if ci == nil {
			continue
		}
		t := &prjpb.TriggeringCLDeps{
			OriginClid: clid,
			DepClids:   make([]int64, len(ci.deps.needToTrigger)),
			Trigger:    ci.pcl.GetTriggers().GetCqVoteTrigger(),
		}
		for i, dep := range ci.deps.needToTrigger {
			t.DepClids[i] = dep.GetClid()
		}
		ret = append(ret, t)
	}
	return ret
}

func computeSortedCLIDs(clinfos map[int64]*clInfo) []int64 {
	// sort cls by clid in descending order to produce a consistent decision
	// for OriginClid.
	if len(clinfos) == 0 {
		return nil
	}
	clids := make([]int64, 0, len(clinfos))
	for clid, _ := range clinfos {
		clids = append(clids, clid)
	}
	sort.Slice(clids, func(i, j int) bool {
		return clids[i] > clids[j]
	})
	return clids
}

// canTriggerCLDeps returns whether triager can schedule a new TriggeringCLDeps
// for a given CL.
func canTriggerCLDeps(clid int64, cls map[int64]*clInfo) bool {
	ci := cls[clid]
	if ci == nil || ci.deps == nil || len(ci.deps.needToTrigger) == 0 {
		return false
	}
	// If the dep is currently being purged or triggered, don't schedule
	// a new task, until they are done. For example, given CL{1-5} with CL1
	// being the bottommost CL, let's say that
	// - the CL author triggers CQ+2 on CL3.
	// - while the TriggeringCLDeps{} for CL{1,2,3} is in progress,
	//   the CL author triggers CQ+2 on CL5.
	//
	// If so, wait until the TriggeringCLDeps{} for CL{1,2,3} is done
	// to remove unusual corner cases.
	if len(ci.runIndexes) > 0 || ci.purgingCL != nil || len(ci.purgeReasons) > 0 || ci.triggeringCLDeps != nil {
		return false
	}
	for _, dep := range ci.pcl.GetDeps() {
		switch dci, ok := cls[dep.GetClid()]; {
		case !ok:
			continue
		// if any of its deps have inflight PurgingCL or TriggeringCLDeps,
		// wait until they are done.
		case dci.purgingCL != nil, len(dci.purgeReasons) > 0, dci.triggeringCLDeps != nil:
			return false
		case len(dci.runIndexes) > 0 && len(dci.deps.needToTrigger) > 0:
			// This is the case where
			// - a dep CL has an ongoing Run,
			// - the dep CL has dependenies, and
			// - at least one of the deps of the dep CL have no CQ+2 votes.
			//
			// Let's say that there are CL{1-3}, with CL1 being the bottommost
			// CL and the following conditions.
			// - CL1 with CQ(0).
			// - CL2 with CQ(+2) and an ongoing run.
			// - CL3 with CQ(+2) and no run.
			//
			// This can happen only if the Run for CL1 failed, but CL2 hasn't
			// ended yet. PM should NOT schedule a new TriggeringCLDeps for CL3,
			// until CL2 ends.
			return false
		}
	}
	return true
}
