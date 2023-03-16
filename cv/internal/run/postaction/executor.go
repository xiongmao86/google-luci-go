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
	"strings"
	"time"

	"go.chromium.org/luci/common/errors"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
	"go.chromium.org/luci/common/retry"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/common/sync/parallel"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common/lease"
	"go.chromium.org/luci/cv/internal/gerrit"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/impl/util"
)

var cancelTag = errors.BoolTag{Key: errors.NewTagKey("op cancelled")}

// Executor executes a PostAction for a Run termination event.
type Executor struct {
	GFactory          gerrit.Factory
	Run               *run.Run
	Payload           *run.OngoingLongOps_Op_ExecutePostActionPayload
	IsCancelRequested func() bool
	Summary           string

	// test function for unit test.
	//
	// Called before CL mutation.
	testBeforeCLMutation func(ctx context.Context, rcl *run.RunCL, req *gerritpb.SetReviewRequest)
}

// Do executes the payload.
func (exe *Executor) Do(ctx context.Context) error {
	if exe.IsCancelRequested() {
		exe.Summary = fmt.Sprintf("PostAction[%s]: op-cancellation requested", exe.actionName())
		return errors.Reason("CancelRequested for Run %q", exe.Run.ID).Err()
	}

	// determine the action handler.
	switch w := exe.Payload.GetAction().GetAction().(type) {
	case *cfgpb.ConfigGroup_PostAction_VoteGerritLabels_:
		return exe.voteGerritLabels(ctx, w.VoteGerritLabels.GetVotes())
	case nil:
		panic(errors.New("action == nil"))
	default:
		panic(errors.Reason("unknown action type %q", w).Err())
	}
}

func (exe *Executor) actionName() string {
	return exe.Payload.GetAction().GetName()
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
	if len(votes) == 0 {
		// This should never happen, as the validation requires the config to
		// have at least one vote in the message.
		return errors.Reason("no votes in the config").Err()
	}
	rcls, err := run.LoadRunCLs(ctx, exe.Run.ID, exe.Run.CLs)
	if err != nil {
		return err
	}

	// This retries the Gerrit APIs by itself until the context is cancelled, or
	// all the executions are permanent failed/succeeded.
	errs := make(errors.MultiError, len(rcls))
	perr := parallel.WorkPool(min(len(rcls), 8), func(work chan<- func() error) {
		labelsToSet := make(map[string]int32, len(votes))
		for _, vote := range votes {
			labelsToSet[vote.GetName()] = vote.GetValue()
		}
		for i, rcl := range rcls {
			rcl := rcl
			work <- func() error {
				req := &gerritpb.SetReviewRequest{
					Project:    rcl.Detail.GetGerrit().GetInfo().GetProject(),
					Number:     rcl.Detail.GetGerrit().GetInfo().GetNumber(),
					RevisionId: rcl.Detail.GetGerrit().GetInfo().GetCurrentRevision(),
					Notify:     gerritpb.Notify_NOTIFY_NONE,
					Labels:     labelsToSet,
				}
				errs[i] = retry.Retry(ctx, exe.makeVoteLabelRetryFactory(), func() error {
					if exe.testBeforeCLMutation != nil {
						exe.testBeforeCLMutation(ctx, rcl, req)
					}
					if exe.IsCancelRequested() {
						return errors.Reason("CL %d: CancelRequested for Run %q", rcl.ID, exe.Run.ID).Tag(cancelTag).Err()
					}
					return util.MutateGerritCL(ctx, exe.GFactory, rcl, req, 2*time.Minute, exe.actionName())
				}, nil)
				return nil
			}
		}
	})
	if perr != nil {
		panic(errors.Reason("parallel.WorkPool returned an error %q", perr).Err())
	}
	exe.setVoteSummary(rcls, errs)
	return errors.Flatten(errs)
}

func (exe *Executor) setVoteSummary(rcls []*run.RunCL, errs errors.MultiError) {
	var failed, cancelled []changelist.ExternalID
	succeeded := make([]changelist.ExternalID, 0, len(rcls))
	for i, err := range errs {
		switch {
		case err == nil:
			succeeded = append(succeeded, rcls[i].ExternalID)
		case cancelTag.In(err):
			cancelled = append(cancelled, rcls[i].ExternalID)
		default:
			failed = append(failed, rcls[i].ExternalID)
		}
	}

	var s strings.Builder
	fmt.Fprintf(&s, "PostAction[%s]: ", exe.actionName())
	switch {
	case len(succeeded) > 0:
		if len(succeeded) == len(rcls) {
			fmt.Fprint(&s, "votes succeeded")
			break
		}
		fmt.Fprintf(&s, "votes partially succeeded\n")
		fmt.Fprintf(&s, "- succeeded: %s", truncatedJoin(succeeded))
		if len(failed) > 0 {
			fmt.Fprintf(&s, "\n- failed: %s", truncatedJoin(failed))
		}
		if len(cancelled) > 0 {
			fmt.Fprintf(&s, "\n- cancelled: %s", truncatedJoin(cancelled))
		}
	case len(failed) > 0:
		if len(failed) == len(rcls) {
			fmt.Fprint(&s, "votes failed")
			break
		}
		if len(cancelled) > 0 {
			fmt.Fprintf(&s, "votes failed on %s, and the votes on %d CLs were cancelled",
				truncatedJoin(failed), len(cancelled))
		}
	default:
		// all cancelled
		fmt.Fprint(&s, "votes cancelled")
	}
	exe.Summary = s.String()
}

func truncatedJoin(ids []changelist.ExternalID) string {
	cut := min(4, len(ids))
	var s strings.Builder
	for i, id := range ids[:cut] {
		fmt.Fprint(&s, id.MustURL())
		if i < cut-1 {
			fmt.Fprint(&s, ", ")
		}
	}
	if cut == len(ids) {
		return s.String()
	}
	fmt.Fprintf(&s, ", ...(and %d more CLs)", len(ids)-cut)
	return s.String()
}

func min(i, j int) int {
	if i < j {
		return i
	}
	return j
}

func max(i, j int) int {
	if i < j {
		return j
	}
	return i
}
