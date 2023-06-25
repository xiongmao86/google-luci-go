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

	"go.chromium.org/luci/server/span"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/spanutil"
	"go.chromium.org/luci/resultdb/internal/tasks/taskspb"
	pb "go.chromium.org/luci/resultdb/proto/v1"

	// Add support for Spanner transactions in TQ.
	_ "go.chromium.org/luci/server/tq/txn/spanner"
)

// MarkSubmittedTasks describes how to route mark submitted tasks.
//
// The handler is implemented in internal/services/submitted.
var MarkSubmittedTasks = tq.RegisterTaskClass(tq.TaskClass{
	ID:            "try-mark-inv-submitted",
	Prototype:     &taskspb.TryMarkInvocationSubmitted{},
	Kind:          tq.Transactional,
	Queue:         "marksubmitted",                 // use a dedicated queue
	RoutingPrefix: "/internal/tasks/marksubmitted", // for routing to "finalizer" service
})
