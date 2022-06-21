// Copyright 2022 The LUCI Authors.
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

package run

import (
	"fmt"
	"sort"
	"time"

	"google.golang.org/protobuf/proto"
)

// Triggers is a convenience type to represent the set of triggers that can be
// present in a CL.
type Triggers []*Trigger

// triggerModes is a special value type to make Has match a set of modes.
type triggerModes map[Mode]struct{}

// cqVoteTriggers represent the set of modes that are caused by a vote on the
// `Commit-Queue` Gerrit label.
var cqVoteTriggers triggerModes = triggerModes{
	FullRun:     struct{}{},
	DryRun:      struct{}{},
	QuickDryRun: struct{}{},
}

// CQVoteTrigger returns the trigger in the set that is caused by a vote on
// the `Commit-Queue` Gerrit label.
func (ts Triggers) CQVoteTrigger() *Trigger {
	return ts.firstInModes(cqVoteTriggers)
}

// Len returns the number of triggers in the set.
func (ts Triggers) Len() int {
	return len(ts)
}

// firstInModes finds one trigger in the set that matches any of the given set
// of modes.
func (ts Triggers) firstInModes(ms triggerModes) *Trigger {
	for _, t := range ts {
		if _, ok := ms[Mode(t.Mode)]; ok {
			return t
		}
	}
	return nil
}

// Has checks whether the given Triggers contain a trigger in the specified
// Mode or set of Modes or a trigger equal to the given trigger.
//
// returns the first Trigger that matches the condition.
// returns nil if there's no match.
func (ts Triggers) Has(target *Trigger) bool {
	for _, t := range ts {
		if proto.Equal(t, target) {
			return true
		}
	}
	return false
}

// HasTriggerChanged checks whether a trigger is no longer valid for a given CL.
//
// A trigger is no longer valid if it is no longer present in the list of
// triggers found in the CL.
func HasTriggerChanged(old *Trigger, triggers Triggers, clURL string) string {
	switch t := triggers.firstInModes(triggerModes{Mode(old.GetMode()): struct{}{}}); {
	case triggers.Len() == 0 || t == nil:
		return fmt.Sprintf("the %s trigger on %s has been removed", old.GetMode(), clURL)
	case !old.GetTime().AsTime().Equal(t.GetTime().AsTime()):
		return fmt.Sprintf(
			"the timestamp of the triggering vote on %s has changed from %s to %s",
			clURL, old.GetTime().AsTime(), t.GetTime().AsTime())
	default:
		// Theoretically, if the triggering user changes, it should also be counted
		// as changed trigger. However, checking whether triggering time has changed
		// is ~enough because it is extremely rare that votes from different users
		// have the exact same timestamp. And even if it really happens, CV won't
		// be able to handle this case because CV will generate the same Run ID as
		// user is not taken into account during ID generation.
		return ""
	}
}

func (ts Triggers) SortedTimestamps() []time.Time {
	ret := make([]time.Time, len(ts))
	for i, t := range ts {
		ret[i] = t.GetTime().AsTime()
	}
	sort.Slice(ret, func(i, j int) bool { return ret[i].Before(ret[j]) })
	return ret
}

func (ts Triggers) MostRecent() *Trigger {
	var ret *Trigger
	for _, t := range ts {
		if ret == nil || t.GetTime().AsTime().After(ret.GetTime().AsTime()) {
			ret = t
		}
	}
	return ret
}
