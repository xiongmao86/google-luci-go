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

package impl

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/eventpb"
	"go.chromium.org/luci/cv/internal/run/impl/longops"
)

// enqueueLongOp enqueues long operations task and updates the given Run's long
// operations state.
func (rp *runProcessor) enqueueLongOps(ctx context.Context, r *run.Run, opIDs ...string) error {
	for _, opID := range opIDs {
		err := rp.tqDispatcher.AddTask(ctx, &tq.Task{
			Title: fmt.Sprintf("%s/long-op/%s/%T", r.ID, opID, r.OngoingLongOps.GetOps()[opID].GetWork()),
			Payload: &eventpb.DoLongOpTask{
				RunId:       string(r.ID),
				OperationId: opID,
			},
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (rm *RunManager) doLongOperation(ctx context.Context, task *eventpb.DoLongOpTask) error {
	notifyCompleted := func(res *eventpb.LongOpCompleted) error {
		switch {
		case res == nil:
			res = &eventpb.LongOpCompleted{OperationId: task.GetOperationId()}
		default:
			res.OperationId = task.GetOperationId()
		}
		return rm.runNotifier.NotifyLongOpCompleted(ctx, common.RunID(task.GetRunId()), res)
	}

	r := &run.Run{ID: common.RunID(task.GetRunId())}
	switch err := datastore.Get(ctx, r); {
	case err == datastore.ErrNoSuchEntity:
		// Highly unexpected. Fail hard.
		return errors.Annotate(err, "Run %q not found", r.ID).Err()
	case err != nil:
		// Will retry.
		return errors.Annotate(err, "failed to load Run %q", r.ID).Tag(transient.Tag).Err()
	case r.OngoingLongOps.GetOps()[task.GetOperationId()] == nil:
		// Highly unexpected. Fail hard.
		return errors.Annotate(err, "Run %q has no outstanding long operation %q", r.ID, task.GetOperationId()).Err()
	}
	op := r.OngoingLongOps.GetOps()[task.GetOperationId()]

	now := clock.Now(ctx)
	d := op.GetDeadline().AsTime()
	if d.Before(now) {
		if err := notifyCompleted(nil); err != nil {
			logging.Errorf(ctx, "Failed to NotifyLongOpCompleted: %s", err)
		}
		return errors.Reason("DoLongRunOperationTask arrived too late (deadline: %s, now %s)", d, now).Err()
	}

	dctx, cancel := clock.WithDeadline(ctx, d)
	defer cancel()

	opBase := longops.Base{
		Run:               r,
		Op:                op,
		IsCancelRequested: longOpCancellationChecker(dctx, r, task.GetOperationId(), 5*time.Second, nil),
	}

	f := rm.doLongOperationWithDeadline
	if rm.testDoLongOperationWithDeadline != nil {
		f = rm.testDoLongOperationWithDeadline
	}
	result, err := f(dctx, &opBase)

	switch {
	case err == nil:
		return notifyCompleted(result)
	case transient.Tag.In(err):
		// Just retry.
		return err
	default:
		// On permanent failure, don't fail task until the Run Manager is notified.
		if nerr := notifyCompleted(result); nerr != nil {
			logging.Errorf(ctx, "Long op %T permanently failed with %s, but also failed to notify Run Manager", op.GetWork(), err)
			return nerr
		}
		return err
	}
}

func (rm *RunManager) doLongOperationWithDeadline(ctx context.Context, opBase *longops.Base) (*eventpb.LongOpCompleted, error) {
	var action interface {
		Do(context.Context) (*eventpb.LongOpCompleted, error)
	}

	switch w := opBase.Op.GetWork().(type) {
	case *run.OngoingLongOps_Op_PostStartMessage:
		action = &longops.PostStartMessageOp{
			Base:     opBase,
			GFactory: rm.gFactory,
		}
	default:
		logging.Errorf(ctx, "unknown LongOp work %T", w)
		// Fail task quickly for backwards compatibility in case of a rollback during
		// future deployment.
		return nil, errors.Reason("Skipping %T", opBase.Op.GetWork()).Tag(tq.Fatal).Err()
	}
	return action.Do(ctx)
}

// longOpCancellationChecker asynchroneously checks whether the given operation
// was requested to be cancelled by the Run Manager.
//
// Spawns a goroutine with lifetime bounded by the given context.
// testChan, if given, will be closed at exit of the background goroutine.
func longOpCancellationChecker(ctx context.Context, initial *run.Run, opID string, interval time.Duration, testChan chan struct{}) func() bool {
	// requested stores 1 if cancellation was requested.
	requested := int32(0)

	// check will be returned to the caller to quickly check if cancellation was
	// requested.
	check := func() bool {
		return atomic.LoadInt32(&requested) == 1
	}

	// reevaluate updates `requested` if necessary and returns whether checking
	// should continue.
	reevaluate := func(r *run.Run, err error) bool {
		switch {
		case err == datastore.ErrNoSuchEntity:
			atomic.StoreInt32(&requested, 1)
			logging.Errorf(ctx, "Run was unexpectedly deleted")
			return false
		case err != nil && ctx.Err() != nil:
			// Context was cancelled or expired.
			return false
		case err != nil:
			logging.Warningf(ctx, "Failed to reload Run, will retry: %s", err)
			return true
		case r.OngoingLongOps == nil || r.OngoingLongOps.GetOps()[opID] == nil:
			atomic.StoreInt32(&requested, 1)
			logging.Warningf(ctx, "Reloaded Run no longer has this operation")
			return false
		case r.OngoingLongOps.GetOps()[opID].GetCancelRequested():
			atomic.StoreInt32(&requested, 1)
			logging.Warningf(ctx, "Cancelation request detected")
			return false
		default:
			return true
		}
	}

	// Perform check on initial Run state immediately.
	// This is useful if TQ task performing long op is retried s.t. the request
	// for cancellation is detected immediately as opposed to during the next
	// reload of the Run.
	if !reevaluate(initial, nil) {
		return check
	}

	// Spawn a background goroutine to poll Run entity in Datastore with the given
	// interval (lower bound).
	go func() {
		if testChan != nil {
			defer close(testChan)
		}

		next := clock.Now(ctx)
		r := initial
		var err error
		for reevaluate(r, err) {
			next = next.Add(interval)
			left := next.Sub(clock.Now(ctx))
			if left > 0 {
				<-clock.After(ctx, left)
			}
			r = &run.Run{ID: initial.ID}
			err = datastore.Get(ctx, r)
		}
	}()

	return check
}
