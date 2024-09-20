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

package tasks

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/swarming/server/model"
	"go.chromium.org/luci/swarming/server/notifications"
	"go.chromium.org/luci/swarming/server/rbe"
	"go.chromium.org/luci/swarming/server/tasks/taskspb"
)

// TestTQTasks mocks tq tasks for task lifecycle management, only used for tests.
type TestTQTasks struct {
	// test functions for tq tasks. Should only be used in tests.
	testEnqueueBatchCancel       func(context.Context, []string, bool, string, int32) error
	testEnqueueChildCancellation func(context.Context, string) error
	testEnqueueRBECancel         func(context.Context, *model.TaskRequest, *model.TaskToRun) error
	testSendOnTaskUpdate         func(context.Context, *model.TaskRequest, *model.TaskResultSummary) error
}

// EnqueueBatchCancel enqueues a tq task to cancel tasks in batch.
func (t TestTQTasks) EnqueueBatchCancel(ctx context.Context, batch []string, killRunning bool, purpose string, retries int32) error {
	if t.testEnqueueBatchCancel != nil {
		return t.testEnqueueBatchCancel(ctx, batch, killRunning, purpose, retries)
	}
	return tq.AddTask(ctx, &tq.Task{Payload: &taskspb.BatchCancelTask{Tasks: batch, KillRunning: killRunning, Retries: retries, Purpose: purpose}})
}

func (t TestTQTasks) enqueueChildCancellation(ctx context.Context, taskID string) error {
	if t.testEnqueueChildCancellation != nil {
		return t.testEnqueueChildCancellation(ctx, taskID)
	}
	return tq.AddTask(ctx, &tq.Task{Payload: &taskspb.CancelChildrenTask{TaskId: taskID}})
}

func (t TestTQTasks) enqueueRBECancel(ctx context.Context, tr *model.TaskRequest, ttr *model.TaskToRun) error {
	if t.testEnqueueRBECancel != nil {
		return t.testEnqueueRBECancel(ctx, tr, ttr)
	}
	return rbe.EnqueueCancel(ctx, tr, ttr)
}

func (t TestTQTasks) sendOnTaskUpdate(ctx context.Context, tr *model.TaskRequest, trs *model.TaskResultSummary) error {
	if t.testSendOnTaskUpdate != nil {
		return t.testSendOnTaskUpdate(ctx, tr, trs)
	}
	return notifications.SendOnTaskUpdate(ctx, tr, trs)
}

// MockTQTasks returns TestTQTasks with mocked tq functions for managing a task's lifecycle.
func MockTQTasks(fakeTaskQueue map[string][]string, mu *sync.Mutex) TestTQTasks {
	mocks := TestTQTasks{}

	mocks.testEnqueueBatchCancel = func(_ context.Context, tasks []string, killRunning bool, purpose string, retries int32) error {
		sort.Strings(tasks)
		mu.Lock()
		defer mu.Unlock()
		sort.Strings(tasks)
		fakeTaskQueue["cancel-tasks-go"] = append(fakeTaskQueue["cancel-tasks-go"], fmt.Sprintf("%q, purpose: %s, retry # %d", tasks, purpose, retries))
		return nil
	}

	mocks.testEnqueueChildCancellation = func(_ context.Context, taskID string) error {
		mu.Lock()
		defer mu.Unlock()
		fakeTaskQueue["cancel-children-tasks-go"] = append(fakeTaskQueue["cancel-children-tasks-go"], taskID)
		return nil
	}

	mocks.testEnqueueRBECancel = func(_ context.Context, tr *model.TaskRequest, ttr *model.TaskToRun) error {
		mu.Lock()
		defer mu.Unlock()
		fakeTaskQueue["rbe-cancel"] = append(fakeTaskQueue["rbe-cancel"], fmt.Sprintf("%s/%s", tr.RBEInstance, ttr.RBEReservation))
		return nil
	}

	mocks.testSendOnTaskUpdate = func(_ context.Context, tr *model.TaskRequest, trs *model.TaskResultSummary) error {
		taskID := model.RequestKeyToTaskID(tr.Key, model.AsRequest)
		if tr.PubSubTopic == "fail-the-task" {
			return errors.New("sorry, was told to fail it")
		}

		mu.Lock()
		defer mu.Unlock()
		if tr.PubSubTopic != "" {
			fakeTaskQueue["pubsub-go"] = append(fakeTaskQueue["pubsub-go"], taskID)
		}
		if tr.HasBuildTask {
			fakeTaskQueue["buildbucket-notify-go"] = append(fakeTaskQueue["buildbucket-notify-go"], taskID)
		}

		return nil
	}
	return mocks
}
