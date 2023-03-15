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

package postaction

import (
	"context"
	"fmt"
	"time"

	"go.chromium.org/luci/common/errors"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
	"go.chromium.org/luci/common/retry"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/common/sync/parallel"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/common/lease"
	"go.chromium.org/luci/cv/internal/gerrit"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/impl/util"
)

// Executor executes a PostAction for a Run termination event.
type Executor struct {
	GFactory          gerrit.Factory
	Run               *run.Run
	Payload           *run.OngoingLongOps_Op_ExecutePostActionPayload
	IsCancelRequested func() bool

	actName string // for logging
	// TODO(ddoman): report run log

	// test function for unit test.
	//
	// Called before CL mutation.
	testBeforeCLMutation func(ctx context.Context, rcl *run.RunCL, req *gerritpb.SetReviewRequest)
}

// Do executes the payload.
func (exe *Executor) Do(ctx context.Context) error {
	act := exe.Payload.GetAction()
	exe.actName = fmt.Sprintf("post-action-%s", act.GetName())

	// determine the action handler.
	switch w := act.GetAction().(type) {
	case *cfgpb.ConfigGroup_PostAction_VoteGerritLabels_:
		return exe.voteGerritLabels(ctx, w.VoteGerritLabels.GetVotes())
	case nil:
		panic(errors.New("action == nil"))
	default:
		panic(errors.Reason("unknown action type %q", w).Err())
	}
}

func (exe *Executor) makeVoteLabelRetryFactory() retry.Factory {
	return lease.RetryIfLeased(transient.Only(func() retry.Iterator {
		return &retry.ExponentialBackoff{
			Limited: retry.Limited{
				Delay:   100 * time.Millisecond,
				Retries: -1, // unlimited
			},
			Multiplier: 2,
			MaxDelay:   1 * time.Minute,
		}
	}))
}

func (exe *Executor) voteGerritLabels(ctx context.Context, votes []*cfgpb.ConfigGroup_PostAction_VoteGerritLabels_Vote) error {
	if exe.IsCancelRequested() {
		return errors.Reason("CancelRequested for Run %q", exe.Run.ID).Err()
	}
	if len(votes) == 0 {
		// This should never happen, as the validation requires the config to
		// have at least one vote in the message.
		return errors.Reason("no votes in the config").Err()
	}
	rcls, err := run.LoadRunCLs(ctx, exe.Run.ID, exe.Run.CLs)
	if err != nil {
		return err
	}
	switch yes, err := exe.shouldCancelVoteAction(ctx, rcls); {
	case err != nil:
		return err
	case yes:
		return nil
	}

	// This retries the Gerrit APIs by itself until the context is cancelled, or
	// all the executions are permanent failed/succeeded.
	return parallel.WorkPool(min(len(rcls), 8), func(work chan<- func() error) {
		labelsToSet := make(map[string]int32, len(votes))
		for _, vote := range votes {
			labelsToSet[vote.GetName()] = vote.GetValue()
		}
		for _, rcl := range rcls {
			rcl := rcl
			work <- func() error {
				req := &gerritpb.SetReviewRequest{
					Project:    rcl.Detail.GetGerrit().GetInfo().GetProject(),
					Number:     rcl.Detail.GetGerrit().GetInfo().GetNumber(),
					RevisionId: rcl.Detail.GetGerrit().GetInfo().GetCurrentRevision(),
					Notify:     gerritpb.Notify_NOTIFY_NONE,
					Labels:     labelsToSet,
				}
				return retry.Retry(ctx, exe.makeVoteLabelRetryFactory(), func() error {
					if exe.testBeforeCLMutation != nil {
						exe.testBeforeCLMutation(ctx, rcl, req)
					}
					if exe.IsCancelRequested() {
						return errors.Reason("CL %d: CancelRequested for Run %q", rcl.ID, exe.Run.ID).Err()
					}
					return util.MutateGerritCL(ctx, exe.GFactory, rcl, req, 2*time.Minute, exe.actName)
				}, nil)
			}
		}
	})
}

func (exe *Executor) shouldCancelVoteAction(ctx context.Context, rcls []*run.RunCL) (bool, error) {
	switch {
	case exe.Run.Status == run.Status_CANCELLED:
		// A Run is cancelled whenver a new patchset is uploaded, but if this
		// point is reached, it implies that the configured Mode condition
		// includes CANCELLED.
		//
		// The votes should be done, whether there was a new ps or not.
		return false, nil
	case exe.Run.Status == run.Status_SUCCEEDED && exe.Run.Mode == run.FullRun:
		// If a FullRun ends, CV uploads a new patchset for a submission.
		// The votes should be done always, if a full run succeeded.
		return false, nil
	}

	latest := make(map[common.CLID]*changelist.CL, len(rcls))
	for _, rcl := range rcls {
		latest[rcl.ID] = &changelist.CL{ID: rcl.ID}
	}
	_, err := changelist.LoadCLsMap(ctx, latest)
	if err != nil {
		// This must be a transient failure.
		return false, err
	}
	for _, rcl := range rcls {
		switch cl, exist := latest[rcl.ID]; {
		case !exist:
			panic(errors.New("impossible; LoadCLsMap removed a key from the given map"))

		// If a new PS was found by CV already, skip the vote action.
		case rcl.Detail.GetPatchset() != cl.Snapshot.GetPatchset():
			// TODO(ddoman): add a run log for this event.
			return true, nil
		default:
		}
	}
	return false, nil
}

func min(i, j int) int {
	if i < j {
		return i
	}
	return j
}
