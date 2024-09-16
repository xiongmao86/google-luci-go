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

package rpcs

import (
	"context"

	apipb "go.chromium.org/luci/swarming/proto/api_v2"
	"go.chromium.org/luci/swarming/server/acls"
	"go.chromium.org/luci/swarming/server/tasks"
)

var cancellationTQTasksMockKey = "cancellation tq tasks"

// CancelTask implements the corresponding RPC method.
func (*TasksServer) CancelTask(ctx context.Context, req *apipb.TaskCancelRequest) (*apipb.CancelResponse, error) {
	taskRequest, err := FetchTaskRequest(ctx, req.TaskId)
	if err != nil {
		return nil, err
	}
	res := State(ctx).ACL.CheckTaskPerm(ctx, taskRequest, acls.PermTasksCancel)
	if !res.Permitted {
		return nil, res.ToGrpcErr()
	}

	can := &tasks.Cancellation{
		TaskID:      req.TaskId,
		KillRunning: req.KillRunning,
		TaskRequest: taskRequest,
	}
	// Add mocks for tq tasks, only needed for tests.
	tqMocks, _ := ctx.Value(&cancellationTQTasksMockKey).(tasks.TestCancellationTQTasks)
	can.TestCancellationTQTasks = tqMocks

	canceled, wasRuning, err := can.Run(ctx)
	if err != nil {
		return nil, err
	}
	return &apipb.CancelResponse{Canceled: canceled, WasRunning: wasRuning}, nil
}
