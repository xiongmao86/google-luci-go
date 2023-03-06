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

package longops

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
	"go.chromium.org/luci/cv/internal/run/eventpb"
	"go.chromium.org/luci/cv/internal/run/impl/util"
)

// ExecutePostActionOp executes a PostAction.
type ExecutePostActionOp struct {
	*Base
	GFactory gerrit.Factory

	postActionName string // for logging
	handler        func(context.Context, *run.RunCL) error
	rcls           []*run.RunCL

	// testPrepCb is a function that gets called after prep().
	//
	// It's to be used in unit tests.
	testPrepCb func()
}

// Do implements Operation interface.
func (op *ExecutePostActionOp) Do(ctx context.Context) (*eventpb.LongOpCompleted, error) {
	if op.IsCancelRequested() {
		return &eventpb.LongOpCompleted{Status: eventpb.LongOpCompleted_CANCELLED}, nil
	}
	if err := op.prep(ctx); err != nil {
		return nil, err
	}
	if op.testPrepCb != nil {
		op.testPrepCb()
	}
	return op.report(op.run(ctx))
}

func (op *ExecutePostActionOp) prep(ctx context.Context) error {
	postAct := op.Op.GetExecutePostAction().GetAction()
	op.postActionName = fmt.Sprintf("post-action-%s", postAct.GetName())
	rcls, err := run.LoadRunCLs(ctx, op.Run.ID, op.Run.CLs)
	if err != nil {
		return errors.Annotate(err, "run.LoadRunCLs").Err()
	}
	op.rcls = rcls
	// TODO(ddoman): cancel the op if the snapshot is no longer the latest.

	switch w := postAct.GetAction().(type) {
	case *cfgpb.ConfigGroup_PostAction_VoteGerritLabels_:
		votes := w.VoteGerritLabels.GetVotes()
		if len(votes) == 0 {
			// This should never happen. If so, it's either
			// - the config validation has a bug,
			// - the stored config got messed up, or
			// - something went wrong badly.
			return errors.Reason("PostAction(%s): Config has no votes", op.postActionName).Err()
		}
		labelsToSet := make(map[string]int32, len(votes))
		for _, vote := range votes {
			labelsToSet[vote.GetName()] = vote.GetValue()
		}
		op.handler = func(ctx context.Context, rcl *run.RunCL) error {
			return errors.Annotate(
				op.voteGerritLabels(ctx, rcl, labelsToSet),
				"PostAction(%s).voteGerritLabels", op.postActionName).Err()
		}
	case nil:
		panic(errors.Reason("PostAction(%s): Action == nil", op.postActionName).Err())
	default:
		panic(errors.Reason("PostAction(%s): unknown action type %q", op.postActionName, w).Err())
	}
	return nil
}

func (op *ExecutePostActionOp) run(ctx context.Context) errors.MultiError {
	// Instead of returning an error on transient errors to get the op retried
	// by CloudTask, this retries the Gerrit APIs by itself until every
	// execution is permanently failed/succeeded/cancelled due to the following
	// reasons.
	//
	// 1) This is a *long* op, and long-ops are set with a deadline. It should
	// be ok to aggresively utilize all the time given to the op, as long as
	// the long-op handler doesn't perform busy waiting.
	//
	// 2) In case there were a mix of success and transient/permanent failures
	// in a multi CL run, the op would have to record and store all the failures
	// and succeeeded executions to avoid unnecessary retries on succeeded or
	// permanent failed CLs in the next long-op retry. The unnecessary Gerrit
	// APIs could be harmful with a large multi CL run that bursts the Gerrit
	// API quotas. Tryjob avoids those by trakcing the status of all the
	// intended tryjobs, but it's an overkill for PostAction.
	exCtx, exStop := context.WithCancel(ctx)
	defer exStop()
	waitCtx, waitStop := context.WithCancel(ctx)
	defer waitStop()
	go func() {
		select {
		case <-waitCtx.Done():
		case <-op.WaitCancelRequest():
			exStop()
		}
	}()

	errs := make(errors.MultiError, len(op.rcls))
	perr := parallel.WorkPool(min(len(op.rcls), 8), func(work chan<- func() error) {
		for i, rcl := range op.rcls {
			i, rcl := i, rcl
			work <- func() error {
				errs[i] = op.handler(exCtx, rcl)
				return nil
			}
		}
	})
	if perr != nil {
		panic(errors.Annotate(perr, "parallel.WorkPool").Err())
	}
	return errs
}

func (op *ExecutePostActionOp) report(errs errors.MultiError) (*eventpb.LongOpCompleted, error) {
	// let's be optismistic.
	status := eventpb.LongOpCompleted_SUCCEEDED
	// TODO(ddoman): handle errors better
	// TODO(ddoman): generate a run log with a summary of the errors.
	var err error
	switch err = errs.First(); {
	case err == nil:
		// the op was completed successfully. return success either cancellation
		// was requested or not.
	case op.IsCancelRequested():
		// This could be that
		// 1) all the attempts failed but cancel was requested
		// after the failures.
		// 2) some attempts were still in progress but cancel was requested.
		status = eventpb.LongOpCompleted_CANCELLED
	default:
		status = eventpb.LongOpCompleted_FAILED
	}
	return &eventpb.LongOpCompleted{
		Status: status,
		Result: &eventpb.LongOpCompleted_ExecutePostAction{},
	}, err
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

func (op *ExecutePostActionOp) voteGerritLabels(ctx context.Context, rcl *run.RunCL, labels map[string]int32) error {
	req := &gerritpb.SetReviewRequest{
		Project:    rcl.Detail.GetGerrit().GetInfo().GetProject(),
		Number:     rcl.Detail.GetGerrit().GetInfo().GetNumber(),
		RevisionId: rcl.Detail.GetGerrit().GetInfo().GetCurrentRevision(),
		Tag:        op.Run.Mode.GerritMessageTag(),
		Notify:     gerritpb.Notify_NOTIFY_NONE,
		Labels:     labels,
	}
	return retry.Retry(ctx, transient.Only(voteRetry), func() error {
		return util.MutateGerritCL(ctx, op.GFactory, rcl, req, 2*time.Minute, op.postActionName)
	}, nil)
}
