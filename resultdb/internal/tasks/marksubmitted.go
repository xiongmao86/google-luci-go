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

package tasks

import (
	"context"

	"go.chromium.org/luci/resultdb/internal/tasks/taskspb"
	"go.chromium.org/luci/server/tq"
)

// MarkSubmittedTasks describes how to route mark submitted tasks.
//
// The handler is implemented in internal/services/marksubmitted.
var MarkSubmittedTasks = tq.RegisterTaskClass(tq.TaskClass{
	ID:            "try-mark-inv-submitted",
	Prototype:     &taskspb.TryMarkInvocationSubmitted{},
	Kind:          tq.Transactional,
	Queue:         "marksubmitted",                 // use a dedicated queue
	RoutingPrefix: "/internal/tasks/marksubmitted", // for routing to "finalizer" service
})

func StartMarkInvocationSubmitted(ctx context.Context, invID string) {
	tq.MustAddTask(ctx, &tq.Task{
		Payload: &taskspb.TryMarkInvocationSubmitted{InvocationId: invID},
		Title:   invID,
	})
}
