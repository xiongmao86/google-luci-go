// Copyright 2020 The LUCI Authors.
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

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/eventpb"
)

func (rp *runProcessor) enqueueLongOp(ctx context.Context, r *run.Run, work *eventpb.LongOpWork) error {
	switch {
	case work.GetDeadline() == nil:
		panic(fmt.Errorf("deadline is required"))
	case work.GetWork() == nil:
		panic(fmt.Errorf("work.work is required"))
	}

	var opID string
	for i := 0; i <= len(r.OngoingLongOps.GetOps()); i++ {
		opID = fmt.Sprintf("%d-%d", r.EVersion, i)
		if _, exists := r.OngoingLongOps.GetOps()[opID]; !exists {
			break
		}
	}
	if opID == "" {
		panic("impossible: tried more different IDs than there were existing Ops")
	}

	return rp.runNotifier.TasksBinding.TQDispatcher.AddTask(ctx, &tq.Task{
		Title: fmt.Sprintf("%s/%s", r.ID, opID),
		Payload: &eventpb.DoLongOpTask{
			RunId:       string(r.ID),
			OperationId: opID,
			Work:        work,
		},
	})
}

func (rm *RunManager) doLongOperation(ctx context.Context, task *eventpb.DoLongOpTask) error {
	notifyCompleted := func(res *eventpb.LongOpResult) error {
		return rm.runNotifier.NotifyLongOpCompleted(ctx, common.RunID(task.GetRunId()), task.GetOperationId(), res)
	}
	bestEffortNotifyCompleted := func(res *eventpb.LongOpResult) {
		if err := notifyCompleted(res); err != nil {
			logging.Errorf(ctx, "Failed to NotifyLongOpCompleted: %s", err)
		}
	}

	now := clock.Now(ctx)
	d := task.GetWork().GetDeadline().AsTime()
	if d.Before(now) {
		bestEffortNotifyCompleted(nil)
		return errors.Reason("DoLongRunOperationTask arrived too late (deadline: %s, now %s)", d, now).Err()
	}

	dctx, cancel := clock.WithDeadline(ctx, d)
	defer cancel()
	result, err := rm.doLongOperationWithDeadline(dctx, task)

	switch {
	case err == nil:
		return notifyCompleted(result)
	case transient.Tag.In(err):
		// Just retry.
		return err
	default:
		bestEffortNotifyCompleted(result)
		return err
	}
}

func (rm *RunManager) doLongOperationWithDeadline(ctx context.Context, task *eventpb.DoLongOpTask) (*eventpb.LongOpResult, error) {
	switch w := task.GetWork().GetWork().(type) {
	case *eventpb.LongOpWork_PostStartMessage:
		// TODO(tandrii): implement.
		logging.Errorf(ctx, "TODO(tandrii): implement LongOp.PostStartMessage(%t)", w.PostStartMessage)
	default:
		logging.Errorf(ctx, "unknown LongOp work %T in %s", w, task)
	}
	// Fail task quickly for backwards compatibility in case of a rollback during
	// future deployment.
	return nil, errors.Reason("Skipping %T in %s", task.GetWork().GetWork(), task).Tag(tq.Fatal).Err()
}
