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
	"container/heap"
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/semaphore"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry"
	"go.chromium.org/luci/common/retry/transient"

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
// CancelTriggersOp doesn't obey the cancellation request to this long op
// because if cancellation is left half-done, a new Run may be created for
// those not yet cancelled CLs.
//
// CancelTriggersOp is a single-use object.
type CancelTriggersOp struct {
	*Base
	GFactory  gerrit.Factory
	CLUpdater CLUpdater
	// CancelConcurrency is the number of CLs that will be cancelled concurrently.
	//
	// Default is 8.
	CancelConcurrency int

	// Set only in test
	onNextItemNotReady func(ctx context.Context, ci *cancelItem)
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
		gFactory:           op.GFactory,
		cancelInputs:       cancelInputs,
		concurrency:        concurrency,
		onNextItemNotReady: op.onNextItemNotReady,
	}

	if err := c.run(ctx); err != nil {
		return nil, err
	}

	longOpStatus := eventpb.LongOpCompleted_SUCCEEDED
	ct := &eventpb.LongOpCompleted_CancelTriggers{
		Results: make([]*eventpb.LongOpCompleted_CancelTriggers_Result, len(cancelInputs)),
	}

	var forceRefresh []*changelist.CL
	var retErr error
	for i, result := range c.results {
		cl := cancelInputs[i].CL
		switch err := result.err; {
		case err == nil:
			ct.Results[i] = &eventpb.LongOpCompleted_CancelTriggers_Result{
				Id:          int64(cl.ID),
				ExternalId:  string(cl.ExternalID),
				CancelledAt: timestamppb.New(result.cancelledAt),
			}
		case cancel.ErrPreconditionFailedTag.In(err) || cancel.ErrPermanentTag.In(err):
			forceRefresh = append(forceRefresh, cl)
			fallthrough
		default:
			longOpStatus = eventpb.LongOpCompleted_FAILED
			ct.Results[i] = &eventpb.LongOpCompleted_CancelTriggers_Result{
				Id:             int64(cl.ID),
				ExternalId:     string(cl.ExternalID),
				FailureMessage: err.Error(),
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
	eg, eCtx := errgroup.WithContext(ctx)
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
		runCLs, err := run.LoadRunCLs(eCtx, op.Run.ID, op.Run.CLs)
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
		cfg, err = prjcfg.GetConfigGroup(eCtx, op.Run.ID.LUCIProject(), op.Run.ConfigGroupID)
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
//
// cancellator maintains a min-heap for all not-yet-cancelled items ordered by
// their `nextAttemptTime`. The root item will be pop-ed from the heap if
// it is ready for another attempt of cancellation. If this cancellation
// fails and a retry is premitted, the item will be pushed back to the heap
// with a new `nextAttemptTime` calculated by the retry iterator. If a retry is
// not premitted, the error will be recorded in its final result.
type cancellator struct {
	cancelInputs []cancel.Input
	concurrency  int
	gFactory     gerrit.Factory

	onNextItemNotReady func(ctx context.Context, ci *cancelItem) // Set only in test

	// Below are the helper fields that will be populated during the execution.

	alreadyCalled int32
	heap          cancelItemsHeap
	heapMu        sync.RWMutex
	results       []*cancelResult
}

type cancelItem struct {
	index         int
	input         cancel.Input
	retryIter     retry.Iterator
	nextAttemptAt time.Time
}
type cancelResult struct {
	cancelledAt time.Time
	err         error
}

// notAttemptedYetErr is the initial error set in cancelResult.
var notAttemptedYetErr = errors.New("not attempted cancellation yet")

func (c *cancellator) init(ctx context.Context) error {
	if atomic.AddInt32(&c.alreadyCalled, 1) > 1 {
		panic(fmt.Errorf("cancellator is called multiple times"))
	}
	c.heap = make(cancelItemsHeap, len(c.cancelInputs))
	now := clock.Now(ctx)
	for i, input := range c.cancelInputs {
		c.heap[i] = &cancelItem{
			index:         i,
			input:         input,
			retryIter:     newCancellationRetryIterator(),
			nextAttemptAt: now,
		}
	}
	heap.Init(&c.heap)
	c.results = make([]*cancelResult, len(c.cancelInputs))
	for i := range c.results {
		c.results[i] = &cancelResult{
			err: notAttemptedYetErr,
		}
	}
	return nil
}

// run cancels the triggers of the provided CLs concurrently and keeps
// retrying on transient or alreadyInLease failure until context is done.
func (c *cancellator) run(ctx context.Context) error {
	if err := c.init(ctx); err != nil {
		return err
	}
	remaining := int32(len(c.cancelInputs))
	sem := semaphore.NewWeighted(int64(c.concurrency))
	for atomic.LoadInt32(&remaining) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !c.isNextItemReady(ctx) {
			// TODO(yiwzhang): for further optimization, this can be made to sleep
			// until the next item is ready. However, one complication is that the
			// next item may change while sleeping because the consumption of an
			// cancelItem is asynchronous and it may push back to the heap as a new
			// root item causing the next item to change.
			if c.onNextItemNotReady != nil {
				c.onNextItemNotReady(ctx, c.peekNextItem())
			}
			continue
		}
		if err := sem.Acquire(ctx, 1); err != nil {
			return err
		}
		go func(ci *cancelItem) {
			defer sem.Release(1)
			if retryItem := c.cancelOne(ctx, ci); retryItem != nil {
				c.pushItem(retryItem)
				return
			}
			atomic.AddInt32(&remaining, -1)
		}(c.popNextItem())
	}
	return nil
}

func (c *cancellator) isNextItemReady(ctx context.Context) bool {
	c.heapMu.RLock()
	defer c.heapMu.RUnlock()
	return c.heap.Len() > 0 && !clock.Now(ctx).Before(c.heap[0].nextAttemptAt)
}

func (c *cancellator) peekNextItem() *cancelItem {
	c.heapMu.Lock()
	defer c.heapMu.Unlock()
	if c.heap.Len() == 0 {
		return nil
	}
	return c.heap[0]
}

func (c *cancellator) popNextItem() *cancelItem {
	c.heapMu.Lock()
	defer c.heapMu.Unlock()
	return heap.Pop(&c.heap).(*cancelItem)
}

func (c *cancellator) pushItem(ci *cancelItem) {
	c.heapMu.Lock()
	defer c.heapMu.Unlock()
	heap.Push(&c.heap, ci)
}

// cancelOne attempts to cancel the given item.
//
// Return the cancelItem for retry with the `nextAttemptTime` set for retirable
// error.
func (c *cancellator) cancelOne(ctx context.Context, ci *cancelItem) (retryItem *cancelItem) {
	result := c.results[ci.index]
	result.err = cancel.Cancel(ctx, c.gFactory, ci.input)
	if result.err == nil {
		result.cancelledAt = clock.Now(ctx)
	} else if delay := ci.retryIter.Next(ctx, result.err); delay != retry.Stop {
		retryItem = ci
		retryItem.nextAttemptAt = clock.Now(ctx).Add(delay)
	}
	return retryItem
}

type cancelItemsHeap []*cancelItem

func (h cancelItemsHeap) Len() int { return len(h) }
func (h cancelItemsHeap) Less(i, j int) bool {
	if h[i].nextAttemptAt.Equal(h[j].nextAttemptAt) {
		return h[i].index < h[j].index
	}
	return h[i].nextAttemptAt.Before(h[j].nextAttemptAt)
}
func (h cancelItemsHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }

func (h *cancelItemsHeap) Push(x interface{}) {
	*h = append(*h, x.(*cancelItem))
}

func (h *cancelItemsHeap) Pop() interface{} {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[0 : n-1]
	return x
}

// cancellationRetryIterator retries on transient failure in an exponential
// fashion. If the error received is alreadyInLease error and the next retry
// is scheduled beyond the lease expiry time, this iterator will adjust the
// the next retry to the time when expires.
type cancellationRetryIterator struct {
	inner retry.Iterator
}

func newCancellationRetryIterator() retry.Iterator {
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
