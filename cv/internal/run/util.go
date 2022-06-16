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

package run

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
	"time"

	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/gae/service/datastore"
)

// Triggers is a convenience type to add methods to a slice of Trigger.
type Triggers []*Trigger

// triggerModes is a special value type to make Has match a set of modes.
type triggerModes map[Mode]struct{}

var StandardCQTriggers triggerModes = triggerModes{
	FullRun: struct{}{},
	DryRun:  struct{}{},
}
var CQVoteTriggers triggerModes = triggerModes{
	FullRun:     struct{}{},
	DryRun:      struct{}{},
	QuickDryRun: struct{}{},
}

func (ts Triggers) Any() *Trigger {
	switch ts.Len() {
	case 0:
		return nil
	case 1:
		return ts[0]
	default:
		// If there's more than one trigger, return one that implies a vote on
		// the commit-queue label for backwards-compatibility.
		return ts.FirstInModes(CQVoteTriggers)
	}
}

func (ts Triggers) Len() int {
	return len(ts)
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

func (ts Triggers) FilterByModes(ms triggerModes) Triggers {
	var ret Triggers
	for _, t := range ts {
		if _, ok := ms[Mode(t.Mode)]; ok {
			ret = append(ret, t)
		}
	}
	return ret
}

func (ts Triggers) FirstInModes(ms triggerModes) *Trigger {
	for _, t := range ts {
		if _, ok := ms[Mode(t.Mode)]; ok {
			return t
		}
	}
	return nil
}

func (ts Triggers) FirstInMode(m Mode) *Trigger {
	return ts.FirstInModes(triggerModes{m: struct{}{}})
}

func (ts Triggers) SortedTimestamps() []time.Time {
	ret := make([]time.Time, len(ts))
	for i, t := range ts {
		ret[i] = t.GetTime().AsTime()
	}
	sort.Slice(ret, func(i, j int) bool { return ret[i].Before(ret[j]) })
	return ret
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

// runHeapKey facilitates heap-based merge of multiple consistently sorted
// ranges of Datastore keys, each range identified by its index.
type runHeapKey struct {
	dsKey   *datastore.Key
	sortKey string
	idx     int
}
type runHeap []runHeapKey

func (r runHeap) Len() int {
	return len(r)
}

func (r runHeap) Less(i int, j int) bool {
	return r[i].sortKey < r[j].sortKey
}

func (r runHeap) Swap(i int, j int) {
	r[i], r[j] = r[j], r[i]
}

func (r *runHeap) Push(x interface{}) {
	*r = append(*r, x.(runHeapKey))
}

func (r *runHeap) Pop() interface{} {
	idx := len(*r) - 1
	v := (*r)[idx]
	(*r)[idx].dsKey = nil // free memory as a good habit.
	*r = (*r)[:idx]
	return v
}

// ComputeCLGroupKey constructs keys for ClGroupKey and the related
// EquivalentClGroupKey.
//
// These are meant to be opaque keys unique to particular set of CLs and
// patchsets for the purpose of grouping together Runs for the same sets of
// patchsets. if isEquivalent is true, then the "min equivalent patchset" is
// used instead of the latest patchset, so that trivial patchsets such as minor
// rebases and CL description updates don't change the key.
func ComputeCLGroupKey(cls []*RunCL, isEquivalent bool) string {
	sort.Slice(cls, func(i, j int) bool {
		// ExternalID includes host and change number but not patchset; but
		// different patchsets of the same CL will never be included in the
		// same list, so sorting on only ExternalID is sufficient.
		return cls[i].ExternalID < cls[j].ExternalID
	})
	h := sha256.New()
	// CL group keys are meant to be opaque keys. We'd like to avoid people
	// depending on CL group key and equivalent CL group key sometimes being
	// equal. We can do this by adding a salt to the hash.
	if isEquivalent {
		h.Write([]byte("equivalent_cl_group_key"))
	}
	separator := []byte{0}
	for i, cl := range cls {
		if i > 0 {
			h.Write(separator)
		}
		h.Write([]byte(cl.Detail.GetGerrit().GetHost()))
		h.Write(separator)
		h.Write([]byte(strconv.FormatInt(cl.Detail.GetGerrit().GetInfo().GetNumber(), 10)))
		h.Write(separator)
		if isEquivalent {
			h.Write([]byte(strconv.FormatInt(int64(cl.Detail.GetMinEquivalentPatchset()), 10)))
		} else {
			h.Write([]byte(strconv.FormatInt(int64(cl.Detail.GetPatchset()), 10)))
		}
	}
	return hex.EncodeToString(h.Sum(nil)[:8])
}

func min(i, j int) int {
	if i < j {
		return i
	}
	return j
}
