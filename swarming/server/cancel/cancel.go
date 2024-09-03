// Copyright 2024 The LUCI Authors.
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

package cancel

import (
	"context"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/datastore"

	apipb "go.chromium.org/luci/swarming/proto/api_v2"
	"go.chromium.org/luci/swarming/server/metrics"
	"go.chromium.org/luci/swarming/server/model"
	"go.chromium.org/luci/swarming/server/notifications"
	"go.chromium.org/luci/swarming/server/rbe"
)

// Run cancels a task if possible.
//
// Ensures that the associated TaskToRun is canceled (when PENDING) and
// updates the TaskResultSummary/TaskRunResult accordingly.
//
// For PENDING tasks, the TaskResultSummary's state is immediately changed.
// For RUNNING tasks, the TaskRunResult.killing bit is immediately set, but their
// state (in TaskRunResult and TaskResultSummary) is not changed yet.
//
// Warning: ACL check must have been done before.
//
// Returns a bool for whether the task was running when being canceled, and
// an err for errors to cancel the task.
func Run(ctx context.Context, taskID string, killRunning bool) (bool, error) {
	trKey, err := model.TaskIDToRequestKey(ctx, taskID)
	if err != nil {
		return false, errors.Annotate(err, "failed to convert task_id %s to task request key", taskID).Err()
	}

	stateChanged := false
	var wasRunning bool
	tr := &model.TaskRequest{Key: trKey}
	trs := &model.TaskResultSummary{Key: model.TaskResultSummaryKey(ctx, trKey)}
	err = datastore.RunInTransaction(ctx, func(ctx context.Context) error {
		if err := datastore.Get(ctx, tr, trs); err != nil {
			return errors.Annotate(err, "datastore error fetching entities for task %s", taskID).Err()
		}

		origState := trs.State
		wasRunning = origState == apipb.TaskState_RUNNING
		if err = RunInTxn(ctx, taskID, tr, trs, killRunning); err != nil {
			return err
		}

		stateChanged = trs.State != origState
		return nil
	}, nil)

	if err != nil {
		return wasRunning, err
	}

	if stateChanged {
		metrics.OnTaskStatusChangeSchedulerLatency(ctx, trs)
	}

	return wasRunning, nil
}

// RunInTxn updates entities of the task to cancel and enqueues the cloud tasks to cancel its children and send notifications.
//
// Mutates TaskResultSummary in place.
//
// Must run in a transaction.
func RunInTxn(ctx context.Context, taskID string, tr *model.TaskRequest, trs *model.TaskResultSummary, killRunning bool) error {
	if datastore.CurrentTransaction(ctx) == nil {
		panic("cancel.RunInTxn must run in a transaction")
	}

	wasRunning := trs.State == apipb.TaskState_RUNNING
	switch {
	case trs.State != apipb.TaskState_PENDING && trs.State != apipb.TaskState_RUNNING:
		// Finished tasks can't be canceled.
		return nil
	case wasRunning && !killRunning:
		return nil
	}

	now := clock.Now(ctx).UTC()
	trs.Abandoned = datastore.NewIndexedNullable(now)
	trs.Modified = now
	toPut := []any{trs}

	cancelPending := func() error {
		// PENDING task can be canceled right away.
		trs.State = apipb.TaskState_CANCELED
		trs.Completed = datastore.NewIndexedNullable(now)

		// Update TaskToRun.
		toRunKey, err := model.TaskRequestToToRunKey(ctx, tr, int(trs.CurrentTaskSlice))
		if err != nil {
			return errors.Annotate(err, "failed to get the TaskToRun key for task %s", taskID).Err()
		}
		toRun := &model.TaskToRun{Key: toRunKey}
		if err = datastore.Get(ctx, toRun); err != nil {
			return errors.Annotate(err, "datastore error fetching TaskToRun for task %s", taskID).Err()
		}

		toRun.Consume("")
		toPut = append(toPut, toRun)
		if err = rbe.EnqueueCancel(ctx, tr, toRun); err != nil {
			return errors.Annotate(err, "failed to cancel RBE resevation for task %s", taskID).Err()
		}
		return nil
	}

	cancelRunning := func() error {
		// Running task's state is not immediately changed, only the killing bit
		// is set.
		// The server will tell the bot to kill the task on the next bot report;
		// then when the bot reports the task has been terminated, set its state
		// to KILLED.
		trr := &model.TaskRunResult{Key: model.TaskRunResultKey(ctx, tr.Key)}
		if err := datastore.Get(ctx, trr); err != nil {
			return errors.Annotate(err, "datastore error fetching TaskRunResult for task %s", taskID).Err()
		}
		trr.Killing = true
		trr.Abandoned = datastore.NewIndexedNullable(now)
		trr.Modified = now
		toPut = append(toPut, trr)

		// TODO(b/355013314): Cancel children tasks.
		return nil
	}

	if wasRunning {
		if err := cancelRunning(); err != nil {
			return err
		}
	} else {
		if err := cancelPending(); err != nil {
			return err
		}
	}

	if putErr := datastore.Put(ctx, toPut...); putErr != nil {
		return errors.Annotate(putErr, "datastore error saving entities for canceling task %s", taskID).Err()
	}

	return errors.Annotate(notifications.SendOnTaskUpdate(ctx, tr, trs), "failed to enqueue pubsub notification cloud tasks for canceling task %s", taskID).Err()
}
