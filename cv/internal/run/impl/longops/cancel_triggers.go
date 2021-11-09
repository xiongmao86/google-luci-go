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

const cancelConcurrency int64 = 8

type CLUpdater interface {
	ScheduleBatch(ctx context.Context, luciProject string, cls []*changelist.CL) error
}

// CancelTriggersOp cancels the triggers for the provided CLs.
//
// CancelTriggersOp omits the cancellation request to this long op. Because,
// if we leave the task half done, a new Run will be created for non-cancelled
// CLs even though it most likely will be purged.
type CancelTriggersOp struct {
	*Base
	GFactory  gerrit.Factory
	CLUpdater CLUpdater
	Requests  []*run.OngoingLongOps_Op_TriggersCancellation_Request
}

// Do actually cancels the triggers.
func (op *CancelTriggersOp) Do(ctx context.Context) (*eventpb.LongOpCompleted, error) {
	op.assertCalledOnce()

	cancelInputs, err := op.makeCancelInputs(ctx)
	if err != nil {
		return nil, err
	}

	cancellator := newCancellator(ctx, cancelInputs, cancelConcurrency)
	if err := cancellator.run(ctx); err != nil {
		return nil, err
	}

	ct := &eventpb.LongOpCompleted_CancelTriggers{
		Results: make([]*eventpb.LongOpCompleted_CancelTriggers_Result, len(cancelInputs)),
	}

	var kickRefresh []*changelist.CL
	var mostSevereErr error

	for i, result := range cancellator.results {
		cl := cancelInputs[i].CL

		switch err := result.err; {
		case err == nil:
			ct.Results[i] = &eventpb.LongOpCompleted_CancelTriggers_Result{
				Id:          int64(cl.ID),
				CancelledAt: timestamppb.New(result.cancelledAt),
			}
		case cancel.ErrPreconditionFailedTag.In(err) || cancel.ErrPermanentTag.In(err):
			kickRefresh = append(kickRefresh, cl)
			fallthrough
		default:
			ct.Results[i] = &eventpb.LongOpCompleted_CancelTriggers_Result{
				Id:             int64(cl.ID),
				FailureMessage: err.Error(),
			}
			logging.Errorf(ctx, "failed to cancel the trigger of CL %d %q: %s", cl.ID, cl.ExternalID, err)
			if mostSevereErr == nil || (transient.Tag.In(mostSevereErr) && !transient.Tag.In(err)) {
				mostSevereErr = err
			}
		}

		if len(kickRefresh) != 0 {
			if err := op.CLUpdater.ScheduleBatch(ctx, op.Run.ID.LUCIProject(), kickRefresh); err != nil {
				logging.Warningf(ctx, "Failed to schedule best-effort force refresh of %d CLs: %s", len(kickRefresh), err)
			}
		}
	}

	switch {
	case mostSevereErr == nil:
		return &eventpb.LongOpCompleted{
			Status: eventpb.LongOpCompleted_SUCCEEDED, // be hopeful by default
			Result: &eventpb.LongOpCompleted_CancelTriggers_{
				CancelTriggers: ct,
			},
		}, nil
	case transient.Tag.In(mostSevereErr):
		return nil, mostSevereErr // expect a retry
	default:
		return &eventpb.LongOpCompleted{
			Status: eventpb.LongOpCompleted_FAILED, // be hopeful by default
			Result: &eventpb.LongOpCompleted_CancelTriggers_{
				CancelTriggers: ct,
			},
		}, mostSevereErr
	}
}

type cancelItem struct {
	index         int
	input         cancel.Input
	retryIter     retry.Iterator
	nextAttemptAt time.Time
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

type leaseErrAwareRetryIterator struct {
	inner retry.Iterator
}

func (l leaseErrAwareRetryIterator) Next(ctx context.Context, err error) time.Duration {
	if leaseErr, ok := lease.IsAlreadyInLeaseErr(err); ok {
		return clock.Until(ctx, leaseErr.ExpireTime)
	}
	return l.inner.Next(ctx, err)
}

type cancellator struct {
	heap      cancelItemsHeap
	heapMu    sync.RWMutex
	sem       *semaphore.Weighted
	remaining int32
	gFactory  gerrit.Factory
	results   []cancelResult
}

type cancelResult struct {
	cancelledAt time.Time
	err         error
}

func newCancellator(ctx context.Context, cancelInputs []cancel.Input, concurrency int64) *cancellator {
	h := make(cancelItemsHeap, len(cancelInputs))
	now := clock.Now(ctx)
	for i, input := range cancelInputs {
		h[i] = &cancelItem{
			index: i,
			input: input,
			retryIter: leaseErrAwareRetryIterator{
				inner: transient.Only(func() retry.Iterator {
					return &retry.ExponentialBackoff{
						Limited: retry.Limited{
							Delay: 100 * time.Millisecond,
						},
						Multiplier: 2,
						MaxDelay:   1 * time.Minute,
					}
				})(),
			},
			nextAttemptAt: now,
		}
	}
	heap.Init(&h)
	results := make([]cancelResult, len(cancelInputs))
	for i := range results {
		results[i].err = notAttemptedYetErr
	}
	return &cancellator{
		heap:      h,
		sem:       semaphore.NewWeighted(concurrency),
		remaining: int32(len(cancelInputs)),
		results:   results,
	}
}

var notAttemptedYetErr = errors.New("not attempted cancellation yet")

func (c *cancellator) run(ctx context.Context) error {
	timer := clock.NewTimer(ctx)
	defer timer.Stop()

	for !c.done() {
		if err := ctx.Err(); err != nil {
			return err
		}

		if wait := c.timeToNextAttempt(ctx); wait > 0 {
			timer.Reset(wait)
			if tr := <-timer.GetC(); tr.Incomplete() {
				// Context was canceled.
				return tr.Err
			}
		} else {
			if err := c.sem.Acquire(ctx, 1); err != nil {
				return err
			}
			go func() {
				defer c.sem.Release(1)
				c.heapMu.Lock()
				ci := heap.Pop(&c.heap).(*cancelItem)
				c.heapMu.Unlock()
				if retry := c.cancelOne(ctx, *ci); retry {
					if wait := c.timeToNextAttempt(ctx); wait > 0 {
						// Force resetting the timer in case retry become the top of the
						// heap.
						timer.Reset(wait)
					}
				}
			}()
		}
	}
	return nil
}

func (c *cancellator) done() bool {
	c.heapMu.RLock()
	defer c.heapMu.RUnlock()
	return c.heap.Len() == 0 && atomic.LoadInt32(&c.remaining) == 0
}

func (c *cancellator) timeToNextAttempt(ctx context.Context) time.Duration {
	c.heapMu.RLock()
	defer c.heapMu.RUnlock()
	return clock.Until(ctx, c.heap[0].nextAttemptAt)
}

func (c *cancellator) cancelOne(ctx context.Context, ci cancelItem) (hasRetry bool) {
	result := c.results[ci.index]
	result.err = cancel.Cancel(ctx, c.gFactory, ci.input)
	if result.err != nil {
		delay := ci.retryIter.Next(ctx, result.err)
		if delay != retry.Stop {
			c.heapMu.Lock()
			ci.nextAttemptAt = clock.Now(ctx).Add(delay)
			heap.Push(&c.heap, ci) // push back to heap for retrying
			c.heapMu.Unlock()
			hasRetry = true
		}
	} else {
		result.cancelledAt = clock.Now(ctx)
	}
	if !hasRetry {
		atomic.AddInt32(&c.remaining, -1)
	}
	return hasRetry
}

func (op *CancelTriggersOp) makeCancelInputs(ctx context.Context) ([]cancel.Input, error) {
	var (
		clsToCancel         []*changelist.CL
		clidToRunCLs        map[common.CLID]*run.RunCL
		cfg                 *prjcfg.ConfigGroup
		allRunCLExternalIDs []changelist.ExternalID
	)
	eg, eCtx := errgroup.WithContext(ctx)
	eg.Go(func() (err error) {
		clids := make(common.CLIDs, len(op.Requests))
		for i, req := range op.Requests {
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

	inputs := make([]cancel.Input, len(op.Requests))
	luciProject := op.Run.ID.LUCIProject()
	for i := range inputs {
		clToCancel, req := clsToCancel[i], op.Requests[i]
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
