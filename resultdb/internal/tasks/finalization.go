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

package tasks

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"time"

	"cloud.google.com/go/spanner"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/rootinvocations"
	"go.chromium.org/luci/resultdb/internal/services/exportnotifier"
	"go.chromium.org/luci/resultdb/internal/tasks/taskspb"
	"go.chromium.org/luci/resultdb/internal/workunits"

	// Add support for Spanner transactions in TQ.
	_ "go.chromium.org/luci/server/tq/txn/spanner"
)

// FinalizationTasks describes how to route finalization tasks.
//
// The handler is implemented in internal/services/finalizer.
var FinalizationTasks = tq.RegisterTaskClass(tq.TaskClass{
	ID:            "try-finalize-inv",
	Prototype:     &taskspb.TryFinalizeInvocation{},
	Kind:          tq.Transactional,
	Queue:         "finalizer",                 // use a dedicated queue
	RoutingPrefix: "/internal/tasks/finalizer", // for routing to "finalizer" service
})

// FinalizeWorkUnitsTask describes how to route finalize work unit tasks.
//
// The handler is implemented in internal/services/finalizer.
var FinalizeWorkUnitsTask = tq.RegisterTaskClass(tq.TaskClass{
	ID:            "finalize-work-units",
	Prototype:     &taskspb.SweepWorkUnitsForFinalization{},
	Kind:          tq.Transactional,
	Queue:         "workunitfinalizer",
	RoutingPrefix: "/internal/tasks/finalizer", // for routing to "finalizer" service
})

// StartInvocationFinalization enqueues a TryFinalizeInvocation task.
//
// The caller is responsible for ensuring that the invocation was
// previously active (except in case of new invocations being created
// in the FINALIZING state).
//
// TODO(nodir): this package is not a great place for this function, but there
// is no better package at the moment. Keep it here for now, but consider a
// new package as the code base grows.
func StartInvocationFinalization(ctx context.Context, id invocations.ID) {
	if id.IsRootInvocation() || id.IsWorkUnit() {
		panic("root invocation and work units shouldn't use legacy finalizer")
	}
	tq.MustAddTask(ctx, &tq.Task{
		Payload: &taskspb.TryFinalizeInvocation{InvocationId: string(id)},
		Title:   string(id),
	})

	// Inform export notifier of the invocation transitioning to
	// FINALIZING.
	exportnotifier.EnqueueTask(ctx, &taskspb.RunExportNotifications{
		InvocationId: string(id),
	})
}

func ScheduleWorkUnitFinalization(ctx context.Context, id workunits.ID) (*spanner.Mutation, error) {
	// set candidate time ???
	taskState, err := rootinvocations.ReadFinalizerTaskState(ctx, id.RootInvocationID)
	if err != nil {
		return nil, err
	}
	if taskState.Pending {
		// skip
		return nil, nil
	}
	// eta of the task is the next minute boundary offset by hash(root_invocation_id) % 60000
	// to distribute load.

	newSequence := taskState.Sequence + 1

	tq.MustAddTask(ctx, &tq.Task{
		Payload: &taskspb.SweepWorkUnitsForFinalization{
			RootInvocationId: string(id.RootInvocationID),
			SequenceNumber:   newSequence,
		},
		Title: fmt.Sprintf("%s-seq-%d", id.RootInvocationID, newSequence),
		ETA:   nextMinuteBoundary(id.RootInvocationID),
	})

	ms := rootinvocations.SetFinalizerPending(id.RootInvocationID, newSequence)
	return ms, nil
}

func nextMinuteBoundary(id rootinvocations.ID) time.Time {
	// Calculate the offset in milliseconds (hash % 60000).
	hash := sha256.Sum256([]byte(id))
	hashInt := binary.BigEndian.Uint32(hash[:4])
	offsetMillis := hashInt % 60000
	offsetDuration := time.Duration(offsetMillis) * time.Millisecond

	now := time.Now()
	thisMinuteWithOffset := now.Truncate(time.Minute).Add(offsetDuration)
	if now.Before(thisMinuteWithOffset) {
		return thisMinuteWithOffset
	}
	return thisMinuteWithOffset.Add(time.Minute)
}
