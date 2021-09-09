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

// Package state defines the model for a Run state.
package state

import (
	"context"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/clock"

	"go.chromium.org/luci/cv/internal/common/tree"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/run"
)

// RunState represents the current state of a Run.
//
// `MUST` use mutation method like `SetXXX` or `ModifyXXX` to modify the state
// so that Run Manager will be able to tell whether State is updated by
// the handler.
type RunState struct {
	run.Run
	logEntries []*run.LogEntry

	// SubmissionScheduled is true if a submission will be attempted after state
	// transition completes.
	SubmissionScheduled bool

	// Helper fields used to track state mutations.
	changed          bool
	submissionCloned bool
	logCloned        bool
}

// ShallowCopy returns a shallow copy of this state and resets the state.
func (rs *RunState) ShallowCopy() *RunState {
	ret := *rs
	ret.changed = false
	ret.submissionCloned = false
	ret.logCloned = false
	return &ret
}

// HasChanged tells whether this state has been changed.
func (rs *RunState) HasChanged() bool {
	return rs.changed
}

func (rs *RunState) SetStatus(s run.Status) {
	rs.changed = true
	rs.Status = s
}

func (rs *RunState) SetStartTime(t time.Time) {
	rs.changed = true
	rs.StartTime = t
}

func (rs *RunState) SetEndTime(t time.Time) {
	rs.changed = true
	rs.EndTime = t
}

func (rs *RunState) ModifySubmission(cb func(*run.Submission)) {
	rs.changed = true
	if !rs.submissionCloned {
		rs.Submission = proto.Clone(rs.Submission).(*run.Submission)
		rs.submissionCloned = true
	}
	cb(rs.Submission)
}

func (rs *RunState) LogEntries() []*run.LogEntry {
	return rs.logEntries
}

func (rs *RunState) AppendLogEntry(logEntry *run.LogEntry) {
	rs.changed = true
	if !rs.logCloned {
		existing := rs.logEntries
		rs.logEntries = make([]*run.LogEntry, len(existing), len(existing)+1)
		copy(rs.logEntries, existing)
	}
	rs.logEntries = append(rs.logEntries, logEntry)
}

// LoadConfigGroup loads the ConfigGroup used by this Run.
func (rs *RunState) LoadConfigGroup(ctx context.Context) (*prjcfg.ConfigGroup, error) {
	return prjcfg.GetConfigGroup(ctx, rs.Run.ID.LUCIProject(), rs.ConfigGroupID)
}

// CheckTree returns whether Tree is open for this Run.
//
// Returns true if no Tree or Options.SkipTreeChecks is configured for this Run.
// Updates the latest result to `run.Submission`.
func (rs *RunState) CheckTree(ctx context.Context, tc tree.Client) (bool, error) {
	treeOpen := true
	if !rs.Options.GetSkipTreeChecks() {
		cg, err := rs.LoadConfigGroup(ctx)
		if err != nil {
			return false, err
		}
		if treeURL := cg.Content.GetVerifiers().GetTreeStatus().GetUrl(); treeURL != "" {
			status, err := tc.FetchLatest(ctx, treeURL)
			if err != nil {
				return false, err
			}
			treeOpen = status.State == tree.Open || status.State == tree.Throttled
			rs.AppendLogEntry(&run.LogEntry{
				Time: timestamppb.New(clock.Now(ctx)),
				Kind: &run.LogEntry_TreeChecked_{
					TreeChecked: &run.LogEntry_TreeChecked{
						Open: treeOpen,
					},
				},
			})
		}
	}
	rs.ModifySubmission(func(sub *run.Submission) {
		sub.TreeOpen = treeOpen
		sub.LastTreeCheckTime = timestamppb.New(clock.Now(ctx).UTC())
	})
	return treeOpen, nil
}
