// Copyright 2025 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package workunitfinalizer implements the task queue handler for the
// batch-based work unit finalizer.
//
// This finalizer processes work units in batches at the root invocation level.
package workunitfinalizer

import (
	"context"

	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/resultdb/internal/tasks/taskspb"

	// Add support for Spanner transactions in TQ.
	_ "go.chromium.org/luci/server/tq/txn/spanner"
)

// FinalizeWorkUnitsTask describes how to route finalize work unit tasks.
var FinalizeWorkUnitsTask = tq.RegisterTaskClass(tq.TaskClass{
	ID:            "finalize-work-units",
	Prototype:     &taskspb.SweepWorkUnitsForFinalization{},
	Kind:          tq.Transactional,
	Queue:         "workunitfinalizer",
	RoutingPrefix: "/internal/tasks/workunitfinalizer",
})

// InitServer initializes a workunitfinalizer server.
func InitServer(srv *server.Server) error {
	FinalizeWorkUnitsTask.AttachHandler(func(ctx context.Context, msg proto.Message) error {
		// TODO: implement the work unit finalizer.
		return nil
	})
	return nil
}
