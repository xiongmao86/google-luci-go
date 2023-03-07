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
	"go.chromium.org/luci/cv/internal/gerrit"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/impl/util"
)

// Executor executes a PostAction for a Run termination event.
type Executor struct {
	// inputs
	gFactory gerrit.Factory
	payload  *run.OngoingLongOps_Op_ExecutePostActionPayload
	rcls     []*run.RunCL

	// internal status
	actionName string // for logging
	handler    func(context.Context, *run.RunCL) error

	// outputs
	LogEntries []*run.LogEntry

	// testPrepCb is a function that gets called after prep().
	//
	// It's to be used in unit tests.
	testPrepCb func()
}

// NewExecutor creates a new Executor.
func NewExecutor(gf gerrit.Factory, rcls []*run.RunCL, payload *run.OngoingLongOps_Op_ExecutePostActionPayload) *Executor {
	return &Executor{
		gFactory: gf,
		rcls:     rcls,
		payload:  payload,
	}
}

// Do executes the payload.
func (exe *Executor) Do(ctx context.Context) error {
	// TODO(ddoman): cancel the op if the snapshot is no longer the latest.
	if err := exe.prep(ctx); err != nil {
		return err
	}
	if exe.testPrepCb != nil {
		exe.testPrepCb()
	}
	return exe.run(ctx)
}

func (exe *Executor) prep(ctx context.Context) error {
	act := exe.payload.GetAction()
	exe.actionName = fmt.Sprintf("post-action-%s", act.GetName())

	// determine the action handler.
	switch w := act.GetAction().(type) {
	case *cfgpb.ConfigGroup_PostAction_VoteGerritLabels_:
		votes := w.VoteGerritLabels.GetVotes()
		if len(votes) == 0 {
			// This should never happen. If so, it's either
			// - the config validation has a bug,
			// - the stored config got messed up, or
			// - something went wrong badly.
			return errors.Reason("PostAction(%s): Config has no votes", exe.actionName).Err()
		}
		labelsToSet := make(map[string]int32, len(votes))
		for _, vote := range votes {
			labelsToSet[vote.GetName()] = vote.GetValue()
		}
		exe.handler = func(ctx context.Context, rcl *run.RunCL) error {
			return errors.Annotate(
				exe.voteGerritLabels(ctx, rcl, labelsToSet),
				"PostAction(%s).voteGerritLabels", exe.actionName).Err()
		}
	case nil:
		panic(errors.Reason("PostAction(%s): Action == nil", exe.actionName).Err())
	default:
		panic(errors.Reason("PostAction(%s): unknown action type %q", exe.actionName, w).Err())
	}
	return nil
}

// voteRetry defines the retry policy for Gerrit label votes.
var voteRetry = func() retry.Iterator {
	return &retry.ExponentialBackoff{
		Limited: retry.Limited{
			Delay: 200 * time.Millisecond,
			// unlimited times until the context gets cancelled
			// or cancel requested
			Retries: -1,
		},
		MaxDelay:   time.Minute,
		Multiplier: 2,
	}
}

func (exe *Executor) voteGerritLabels(ctx context.Context, rcl *run.RunCL, labels map[string]int32) error {
	req := &gerritpb.SetReviewRequest{
		Project:    rcl.Detail.GetGerrit().GetInfo().GetProject(),
		Number:     rcl.Detail.GetGerrit().GetInfo().GetNumber(),
		RevisionId: rcl.Detail.GetGerrit().GetInfo().GetCurrentRevision(),
		Notify:     gerritpb.Notify_NOTIFY_NONE,
		Labels:     labels,
	}
	return retry.Retry(ctx, transient.Only(voteRetry), func() error {
		return util.MutateGerritCL(ctx, exe.gFactory, rcl, req, 2*time.Minute, exe.actionName)
	}, nil)
}

func (exe *Executor) run(ctx context.Context) error {
	// This retries the Gerrit APIs by itself until the context is cancelled, or
	// all the executions are permanent failed/succeeded.
	//
	// 1) PostAction is a *long* op, and long-ops are set with a deadline.
	// It should be ok to aggresively utilize all the time given to the op, as
	// long as the long-op handler doesn't perform busy waiting.
	// 2) This could return the transient error so that the long-op task would
	// be retried by CloudTask. However, in case there were a mix of transient
	// and permanent successes/failures, the retried long-op will have to
	// retry the post action against all the RunCLs, even though CV could
	// execute the action for some of them in a prior run. Those unnecessary
	// Gerrit API calls could be harmful for a large multi CL run, which may
	// fast burn Gerrit API quotas.
	//
	// tryjob avoids (2) by tracking the status of all the triggered tryjobs
	// in DS. bq avoids (2) with a TQ deduplication key. However, doing so for
	// PostAction seem overkill, and self-retrying on transient errors seems
	// beneficial. self-retry can produce more accurate RunLogs. If long-op
	// task is retried, it'd become tricky to report the interim run logs.
	errs := make(errors.MultiError, len(exe.rcls))
	perr := parallel.WorkPool(min(len(exe.rcls), 8), func(work chan<- func() error) {
		for i, rcl := range exe.rcls {
			i, rcl := i, rcl
			work <- func() error {
				errs[i] = exe.handler(ctx, rcl)
				return nil
			}
		}
	})
	if perr != nil {
		panic(errors.Annotate(perr, "parallel.WorkPool").Err())
	}
	return errors.Flatten(errs)
}

func min(i, j int) int {
	if i < j {
		return i
	}
	return j
}
