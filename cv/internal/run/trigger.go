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

	"go.chromium.org/luci/common/data/stringset"
)

func MakeTriggers(vals []*Trigger) *Triggers {
	ret := &Triggers{}
	for _, v := range vals {
		ret.Add(v)
	}
	return ret
}

func (ts *Triggers) Empty() bool {
	return ts.CQVoteTrigger == nil && ts.NewPatchsetRunTrigger == nil
}

// cqVoteTriggers represent the set of modes that are triggered by a vote on
// the `Commit-Queue` Gerrit label.
var cqVoteTriggers = stringset.NewFromSlice(string(FullRun), string(DryRun), string(QuickDryRun))

// Add sets the appropriate trigger field in the collection to the given value.
//
// Note that this may overwrite a previously set trigger.
func (ts *Triggers) Add(val *Trigger) {
	switch Mode(val.GetMode()) {
	case NewPatchsetRun:
		ts.NewPatchsetRunTrigger = val
	case FullRun, DryRun, QuickDryRun:
		ts.CQVoteTrigger = val
	default:
		// As of June '22 all additional modes are also `Commit-Queue` label
		// modes.
		ts.CQVoteTrigger = val
	}
}

// All returns all triggers in the collection as a slice.
func (ts *Triggers) All() []*Trigger {
	if ts == nil {
		return nil
	}
	ret := make([]*Trigger, 0, ts.Len())
	if ts.CQVoteTrigger != nil {
		ret = append(ret, ts.CQVoteTrigger)
	}
	if ts.NewPatchsetRunTrigger != nil {
		ret = append(ret, ts.NewPatchsetRunTrigger)
	}
	return ret
}

// Len returns the number of triggers in the collection.
func (ts *Triggers) Len() int {
	l := 0
	if ts.CQVoteTrigger != nil {
		l++
	}
	if ts.NewPatchsetRunTrigger != nil {
		l++
	}
	return l
}

// Has checks whether the collection has the given trigger.
func (ts *Triggers) Has(target *Trigger) bool {
	for _, t := range ts.All() {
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
func HasTriggerChanged(old *Trigger, ts *Triggers, clURL string) string {
	var t *Trigger
	switch old.GetMode() {
	case ts.CQVoteTrigger.GetMode():
		t = ts.CQVoteTrigger
	case ts.NewPatchsetRunTrigger.GetMode():
		t = ts.NewPatchsetRunTrigger
	}
	switch {
	case ts.Len() == 0 || t == nil:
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

func (ts *Triggers) SortedTimestamps() []time.Time {

	ret := make([]time.Time, 0, 2)
	for _, t := range ts.All() {
		ret = append(ret, t.GetTime().AsTime())
	}
	sort.Slice(ret, func(i, j int) bool { return ret[i].Before(ret[j]) })
	return ret
}

func (ts *Triggers) MostRecent() *Trigger {
	var ret *Trigger
	for _, t := range ts.All() {
		if ret == nil || t.GetTime().AsTime().After(ret.GetTime().AsTime()) {
			ret = t
		}
	}
	return ret
}
