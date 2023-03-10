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

package longops

import (
	"context"
	"fmt"
	"time"

	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry"
	"go.chromium.org/luci/common/retry/transient"

	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/common/lease"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/gerrit"
	"go.chromium.org/luci/cv/internal/gerrit/trigger"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/eventpb"
)

// ResetTriggersOp resets the triggers for the provided CLs.
//
// ResetTriggersOp keeps retrying on lease error and transient failure for each
// CL till the long op deadline is exceeded or reset either succeeds
// or fails non-transiently.
//
// ResetTriggersOp doesn't obey longop's cancellation request because if
// this long op is left half-done, for example, triggers on half of the CLs are
// untouched, a new Run may be created for those CLs.
//
// ResetTriggersOp is a single-use object.
type ResetTriggersOp struct {
	*Base
	GFactory  gerrit.Factory
	CLMutator *changelist.Mutator
	// Concurrency is the number of CLs that will be reset concurrently.
	//
	// Default is 8.
	Concurrency int

	// testAfterTryResetFn is always called after each try to reset the trigger
	// of a CL.
	//
	// This is only set for testing purpose.
	testAfterTryResetFn func()
}

const defaultConcurrency = 8

// Do actually resets the triggers.
func (op *ResetTriggersOp) Do(ctx context.Context) (*eventpb.LongOpCompleted, error) {
	op.assertCalledOnce()

	inputs, err := op.loadInputs(ctx)
	if err != nil {
		return nil, err
	}

	wp := RetryAwareWorkPool[trigger.ResetInput]{
		NumWorker: min(op.Concurrency, len(inputs)),
		WorkFn: func(ri trigger.ResetInput) error {
			return trigger.Reset(ctx, ri)
		},
		ShouldRetry: func(err error) bool {
			_, isLeaseErr := lease.IsAlreadyInLeaseErr(err)
			return isLeaseErr || transient.Tag.In(err)
		},
		RetryFactory: makeRetryFactory(),
	}

	results, err := wp.Do(ctx, inputs)
	if err != nil {
		return nil, err
	}
	longOpStatus := eventpb.LongOpCompleted_SUCCEEDED // be optimistic
	rt := &eventpb.LongOpCompleted_ResetTriggers{
		Results: make([]*eventpb.LongOpCompleted_ResetTriggers_Result, len(results)),
	}
	var lastTransErr, lastPermErr error
	for i, result := range results {
		cl := results[i].WorkItem.CL
		rt.Results[i] = &eventpb.LongOpCompleted_ResetTriggers_Result{
			Id:         int64(cl.ID),
			ExternalId: string(cl.ExternalID),
		}
		switch err := result.Err; {
		case err == nil:
			rt.Results[i].Detail = &eventpb.LongOpCompleted_ResetTriggers_Result_SuccessInfo{
				SuccessInfo: &eventpb.LongOpCompleted_ResetTriggers_Result_Success{
					ResetAt: timestamppb.New(result.SucceededAt),
				},
			}
		default:
			longOpStatus = eventpb.LongOpCompleted_FAILED
			rt.Results[i].Detail = &eventpb.LongOpCompleted_ResetTriggers_Result_FailureInfo{
				FailureInfo: &eventpb.LongOpCompleted_ResetTriggers_Result_Failure{
					FailureMessage: err.Error(),
				},
			}
			logging.Errorf(ctx, "failed to reset the trigger of CL %d %q: %s", cl.ID, cl.ExternalID, err)
			if transient.Tag.In(err) {
				lastTransErr = err
			} else {
				lastPermErr = err
			}
		}
	}
	ret := &eventpb.LongOpCompleted{
		Status: longOpStatus,
		Result: &eventpb.LongOpCompleted_ResetTriggers_{
			ResetTriggers: rt,
		},
	}
	switch ctxErr := ctx.Err(); {
	// Returns the event in error case as well because the event will be
	// reported back to Run Manager.
	case ctxErr == context.DeadlineExceeded:
		logging.Errorf(ctx, "running out of time to reset triggers")
		return ret, ctxErr
	case ctxErr == context.Canceled:
		logging.Errorf(ctx, "context is cancelled while resetting triggers")
		return ret, ctxErr
	case ctxErr != nil:
		panic(fmt.Errorf("unexpected context error: %s", ctxErr))
	case lastPermErr != nil:
		return ret, lastPermErr
	case lastTransErr != nil:
		// Don't return a transient error to prevent long op from retrying.
		// The transient error should have been retried many times in this long op.
		return ret, transient.Tag.Off().Apply(lastTransErr)
	default:
		return ret, nil
	}
}

func (op *ResetTriggersOp) loadInputs(ctx context.Context) ([]trigger.ResetInput, error) {
	var (
		clsToReset []*changelist.CL
		triggers   map[common.CLID]*run.Triggers
		cfg        *prjcfg.ConfigGroup
	)
	eg, ctx := errgroup.WithContext(ctx)
	requests := op.Op.GetResetTriggers().GetRequests()
	eg.Go(func() (err error) {
		clids := make(common.CLIDs, len(requests))
		for i, req := range requests {
			clids[i] = common.CLID(req.Clid)
		}
		clsToReset, err = changelist.LoadCLsByIDs(ctx, clids)
		return err
	})
	eg.Go(func() error {
		runCLs, err := run.LoadRunCLs(ctx, op.Run.ID, op.Run.CLs)
		if err != nil {
			return err
		}
		triggers = make(map[common.CLID]*run.Triggers, len(runCLs))
		for _, runCL := range runCLs {
			triggers[runCL.ID] = triggers[runCL.ID].WithTrigger(runCL.Trigger)
		}
		return nil
	})
	eg.Go(func() (err error) {
		cfg, err = prjcfg.GetConfigGroup(ctx, op.Run.ID.LUCIProject(), op.Run.ConfigGroupID)
		return err
	})
	if err := eg.Wait(); err != nil {
		return nil, err
	}

	inputs := make([]trigger.ResetInput, len(requests))
	luciProject := op.Run.ID.LUCIProject()
	for i := range requests {
		cl, req := clsToReset[i], requests[i]
		inputs[i] = trigger.ResetInput{
			CL:                cl,
			Triggers:          triggers[cl.ID],
			LUCIProject:       luciProject,
			Message:           req.Message,
			Requester:         "Trigger Reset",
			Notify:            convertToGerritWhoms(req.Notify),
			LeaseDuration:     time.Minute,
			ConfigGroups:      []*prjcfg.ConfigGroup{cfg},
			AddToAttentionSet: convertToGerritWhoms(req.AddToAttention),
			AttentionReason:   req.AddToAttentionReason,
			GFactory:          op.GFactory,
			CLMutator:         op.CLMutator,
		}
	}
	return inputs, nil
}

func convertToGerritWhoms(whoms []run.OngoingLongOps_Op_ResetTriggers_Whom) gerrit.Whoms {
	ret := make(gerrit.Whoms, len(whoms))
	for i, whom := range whoms {
		switch whom {
		case run.OngoingLongOps_Op_ResetTriggers_OWNER:
			ret[i] = gerrit.Owner
		case run.OngoingLongOps_Op_ResetTriggers_REVIEWERS:
			ret[i] = gerrit.Reviewers
		case run.OngoingLongOps_Op_ResetTriggers_CQ_VOTERS:
			ret[i] = gerrit.CQVoters
		case run.OngoingLongOps_Op_ResetTriggers_PS_UPLOADER:
			ret[i] = gerrit.PSUploader
		default:
			panic(fmt.Errorf("unrecognized whom [%s] in trigger reset", whom))
		}
	}
	return ret
}

func makeRetryFactory() retry.Factory {
	return func() retry.Iterator {
		return &resetRetryIterator{
			inner: &retry.ExponentialBackoff{
				Limited: retry.Limited{
					Delay:   100 * time.Millisecond,
					Retries: -1, // unlimited
				},
				Multiplier: 2,
				MaxDelay:   1 * time.Minute,
			},
		}
	}
}

// resetRetryIterator retries on transient failure in an exponential
// fashion. If the error is alreadyInLease, this iterator returns the earliest
// time of the lease expiry and the inner's iterator next retry.
type resetRetryIterator struct {
	inner retry.Iterator
}

// Next implements retry.Iterator
func (c resetRetryIterator) Next(ctx context.Context, err error) time.Duration {
	switch leaseErr, isLeaseErr := lease.IsAlreadyInLeaseErr(err); {
	case isLeaseErr:
		innerNext := c.inner.Next(ctx, err)
		if timeToExpire := clock.Until(ctx, leaseErr.ExpireTime); timeToExpire > 0 && timeToExpire < innerNext {
			return timeToExpire
		}
		return innerNext
	case transient.Tag.In(err):
		return c.inner.Next(ctx, err)
	default:
		return retry.Stop
	}
}
