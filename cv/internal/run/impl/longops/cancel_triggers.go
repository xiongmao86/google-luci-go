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
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/common/sync/dispatcher"
	"go.chromium.org/luci/common/sync/dispatcher/buffer"

	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/common/lease"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/gerrit"
	"go.chromium.org/luci/cv/internal/gerrit/cancel"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/eventpb"
)

// CancelTriggersOp cancels the triggers for the provided CLs.
//
// CancelTriggersOp keeps retrying on lease error and transient failure for each
// CL till the long op deadline is exceeded or cancellation either succeeds
// or fails non-transiently.
//
// CancelTriggersOp doesn't obey longop's cancellation request because if
// triggers cancellation is left half-done, a new Run may be created for
// those not yet cancelled triggers.
//
// CancelTriggersOp is a single-use object.
type CancelTriggersOp struct {
	*Base
	GFactory  gerrit.Factory
	CLUpdater clUpdater
	// CancelConcurrency is the number of CLs that will be cancelled concurrently.
	//
	// Default is 8.
	CancelConcurrency int
}

const defaultCancelConcurrency = 8

// Do actually cancels the triggers.
func (op *CancelTriggersOp) Do(ctx context.Context) (*eventpb.LongOpCompleted, error) {
	op.assertCalledOnce()

	cancelInputs, err := op.makeCancelInputs(ctx)
	if err != nil {
		return nil, err
	}
	concurrency := op.CancelConcurrency
	if concurrency == 0 {
		concurrency = defaultCancelConcurrency
	}
	concurrency = min(concurrency, len(cancelInputs))

	c := &cancellator{
		gFactory:     op.GFactory,
		cancelInputs: cancelInputs,
		concurrency:  concurrency,
	}

	results, err := c.run(ctx)
	if err != nil {
		return nil, err
	}

	longOpStatus := eventpb.LongOpCompleted_SUCCEEDED
	ct := &eventpb.LongOpCompleted_CancelTriggers{
		Results: make([]*eventpb.LongOpCompleted_CancelTriggers_Result, len(cancelInputs)),
	}

	var forceRefresh []*changelist.CL
	var retErr error
	for i, result := range results {
		cl := cancelInputs[i].CL
		switch err := result.err; {
		case err == nil:
			ct.Results[i] = &eventpb.LongOpCompleted_CancelTriggers_Result{
				Id:         int64(cl.ID),
				ExternalId: string(cl.ExternalID),
				Detail: &eventpb.LongOpCompleted_CancelTriggers_Result_SuccessInfo{
					SuccessInfo: &eventpb.LongOpCompleted_CancelTriggers_Result_Success{
						CancelledAt: timestamppb.New(result.cancelledAt),
					},
				},
			}
		case cancel.ErrPreconditionFailedTag.In(err) || cancel.ErrPermanentTag.In(err):
			forceRefresh = append(forceRefresh, cl)
			fallthrough
		default:
			longOpStatus = eventpb.LongOpCompleted_FAILED
			ct.Results[i] = &eventpb.LongOpCompleted_CancelTriggers_Result{
				Id:         int64(cl.ID),
				ExternalId: string(cl.ExternalID),
				Detail: &eventpb.LongOpCompleted_CancelTriggers_Result_FailureInfo{
					FailureInfo: &eventpb.LongOpCompleted_CancelTriggers_Result_Failure{
						FailureMessage: err.Error(),
					},
				},
			}
			logging.Errorf(ctx, "failed to cancel the trigger of CL %d %q: %s", cl.ID, cl.ExternalID, err)
			if retErr == nil || (transient.Tag.In(retErr) && !transient.Tag.In(err)) {
				// if non-transient error is available, return it instead of transient
				// error
				retErr = err
			}
		}
	}

	if len(forceRefresh) != 0 {
		if err := op.CLUpdater.ScheduleBatch(ctx, op.Run.ID.LUCIProject(), forceRefresh); err != nil {
			logging.Warningf(ctx, "Failed to schedule best-effort force refresh of %d CLs: %s", len(forceRefresh), err)
		}
	}

	if retErr != nil {
		// Don't mark retErr as transient to prevent long op from retrying.
		// The transient error should have been retried many times in this long
		// op.
		retErr = transient.Tag.Off().Apply(retErr)
	}
	return &eventpb.LongOpCompleted{
		Status: longOpStatus,
		Result: &eventpb.LongOpCompleted_CancelTriggers_{
			CancelTriggers: ct,
		},
	}, retErr
}

func (op *CancelTriggersOp) makeCancelInputs(ctx context.Context) ([]cancel.Input, error) {
	var (
		clsToCancel         []*changelist.CL
		clidToRunCLs        map[common.CLID]*run.RunCL
		cfg                 *prjcfg.ConfigGroup
		allRunCLExternalIDs []changelist.ExternalID
	)
	eg, ctx := errgroup.WithContext(ctx)
	requests := op.Op.GetCancelTriggers().GetRequests()
	eg.Go(func() (err error) {
		clids := make(common.CLIDs, len(requests))
		for i, req := range requests {
			clids[i] = common.CLID(req.Clid)
		}
		clsToCancel, err = changelist.LoadCLs(ctx, clids)
		return err
	})
	eg.Go(func() error {
		runCLs, err := run.LoadRunCLs(ctx, op.Run.ID, op.Run.CLs)
		if err != nil {
			return err
		}
		clidToRunCLs = make(map[common.CLID]*run.RunCL, len(runCLs))
		allRunCLExternalIDs = make([]changelist.ExternalID, len(runCLs))
		for i, runCL := range runCLs {
			clidToRunCLs[runCL.ID] = runCL
			allRunCLExternalIDs[i] = runCL.ExternalID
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

	inputs := make([]cancel.Input, len(requests))
	luciProject := op.Run.ID.LUCIProject()
	for i := range inputs {
		clToCancel, req := clsToCancel[i], requests[i]
		inputs[i] = cancel.Input{
			CL:                clToCancel,
			Trigger:           clidToRunCLs[clToCancel.ID].Trigger,
			LUCIProject:       luciProject,
			Message:           req.Message,
			Requester:         "Trigger Cancellation",
			Notify:            convertToCancelWhom(req.Notify),
			LeaseDuration:     time.Minute,
			ConfigGroups:      []*prjcfg.ConfigGroup{cfg},
			RunCLExternalIDs:  allRunCLExternalIDs,
			AddToAttentionSet: convertToCancelWhom(req.AddToAttention),
			AttentionReason:   req.AddToAttentionReason,
		}
	}
	return inputs, nil
}

func convertToCancelWhom(whoms []run.OngoingLongOps_Op_TriggersCancellation_Whom) cancel.Whom {
	ret := cancel.NONE
	for _, whom := range whoms {
		switch whom {
		case run.OngoingLongOps_Op_TriggersCancellation_OWNER:
			ret |= cancel.OWNER
		case run.OngoingLongOps_Op_TriggersCancellation_REVIEWERS:
			ret |= cancel.REVIEWERS
		case run.OngoingLongOps_Op_TriggersCancellation_VOTERS:
			ret |= cancel.VOTERS
		default:
			panic(fmt.Errorf("unrecognized whom [%s] in trigger cancellation", whom))
		}
	}
	return ret
}

// cancellator is used to concurrently cancel triggers of CLs and retry on
// transient or alreadyInLease failure.
type cancellator struct {
	cancelInputs []cancel.Input
	concurrency  int
	gFactory     gerrit.Factory
}

type cancelItem struct {
	index int
	input cancel.Input
}
type cancelResult struct {
	cancelledAt time.Time
	err         error
}

// notAttemptedYetErr is the initial error set in cancelResult.
var notAttemptedYetErr = errors.New("not attempted cancellation yet")

// run cancels the triggers of the provided CLs concurrently and keeps
// retrying on transient or alreadyInLease failure until context is done.
func (c *cancellator) run(ctx context.Context) ([]*cancelResult, error) {
	results := make([]*cancelResult, len(c.cancelInputs))
	for i := range results {
		results[i] = &cancelResult{
			err: notAttemptedYetErr,
		}
	}

	dc := c.makeDispatcherChannel(ctx, results)

	for i, input := range c.cancelInputs {
		dc.C <- cancelItem{index: i, input: input}
	}
	dc.Close()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-dc.DrainC:
		return results, nil
	}
}

func (c *cancellator) makeDispatcherChannel(ctx context.Context, results []*cancelResult) dispatcher.Channel {
	dc, err := dispatcher.NewChannel(ctx, &dispatcher.Options{
		ErrorFn: func(failedBatch *buffer.Batch, err error) (retry bool) {
			_, isLeaseErr := lease.IsAlreadyInLeaseErr(err)
			return isLeaseErr || transient.Tag.In(err)
		},
		DropFn: dispatcher.DropFnQuiet,
		Buffer: buffer.Options{
			MaxLeases:     c.concurrency,
			BatchItemsMax: 1,
			FullBehavior: &buffer.BlockNewItems{
				MaxItems: len(c.cancelInputs),
			},
			Retry: c.makeRetryFactory(),
		},
	}, func(data *buffer.Batch) error {
		ci, ok := data.Data[0].Item.(cancelItem)
		if !ok {
			panic(fmt.Errorf("unexpected batch data item %s", data.Data[0].Item))
		}
		result := results[ci.index]
		result.err = cancel.Cancel(ctx, c.gFactory, ci.input)
		if result.err == nil {
			result.cancelledAt = clock.Now(ctx)
		}
		return result.err

	})
	if err != nil {
		panic(fmt.Errorf("unexpected failure when creating dispatcher channel: %s", err))
	}
	return dc
}

func (c *cancellator) makeRetryFactory() retry.Factory {
	return func() retry.Iterator {
		return &cancellationRetryIterator{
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

// cancellationRetryIterator retries on transient failure in an exponential
// fashion. If the error received is alreadyInLease error and the next retry
// is scheduled beyond the lease expiry time, this iterator will adjust the
// the next retry to the time when expires.
type cancellationRetryIterator struct {
	inner retry.Iterator
}

// Next implements retry.Iterator
func (c cancellationRetryIterator) Next(ctx context.Context, err error) time.Duration {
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
