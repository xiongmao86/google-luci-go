// Copyright 2025 The LUCI Authors.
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
	"time"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"

	apipb "go.chromium.org/luci/swarming/proto/api_v2"
	"go.chromium.org/luci/swarming/server/model"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// UpdateOp represents an operation of a bot updating the task it's running.
//
// The task being updated is expected to remain running after the update. To
// update a task to complete it, use CompleteOp.
type UpdateOp struct {
	// TaskRequest entity key.
	RequestKey *datastore.Key

	// ID of the bot sending the task update.
	BotID string

	// Updates of the ask.
	// CostUSD is an approximate bot time cost spent executing this task.
	CostUSD float64
	// Output is the data to append to the stdout content for the task.
	Output []byte
	// OutputChunkStart is the index of output in the stdout stream.
	OutputChunkStart int64

	trr *model.TaskRunResult
	trs *model.TaskResultSummary
	now time.Time
}

type UpdateTxnOutcome struct {
	// True if updated, false if the task cannot be performed, e.g. the task has
	// been completed.
	Updated bool

	// Task State after the update. Usually it should still be RUNNING. But it's
	// possible that the task has been completed with "BOT_DIED" state.
	// In fact those two states  lead to the same bot event BotTaskUpdate,
	// so maybe it's not needed.
	TaskState apipb.TaskState

	// Whether the bot should stop running the task.
	MustStop bool
}

func (m *managerImpl) UpdateTxn(ctx context.Context, op *UpdateOp) (*UpdateTxnOutcome, error) {
	taskID := model.RequestKeyToTaskID(op.RequestKey, model.AsRunResult)
	trr := &model.TaskRunResult{Key: model.TaskRunResultKey(ctx, op.RequestKey)}
	trs := &model.TaskResultSummary{Key: model.TaskResultSummaryKey(ctx, op.RequestKey)}
	switch err := datastore.Get(ctx, trr, trs); {
	case errors.Is(err, datastore.ErrNoSuchEntity):
		return nil, status.Errorf(codes.NotFound, "task %q not found", taskID)
	case err != nil:
		return nil, status.Errorf(codes.Internal, "failed to get task %q: %s", taskID, err)
	}

	if trr.BotID != op.BotID {
		return nil, status.Errorf(codes.InvalidArgument, "task %q is not running by bot %q", taskID, op.BotID)
	}

	if !trs.IsActive() {
		if trs.State == apipb.TaskState_BOT_DIED {
			return &UpdateTxnOutcome{Updated: false, TaskState: trs.State, MustStop: true}, nil
		}
		return nil, status.Errorf(codes.FailedPrecondition, "task %q is already completed", taskID)
	}

	toPut := []any{trr, trs}
	op.trr = trr
	op.trs = trs
	op.now = clock.Now(ctx).UTC()

	trr.CostUSD = max(trr.CostUSD, op.CostUSD)
	trr.ServerVersions = addServerVersion(trr.ServerVersions, m.serverVersion)
	trs.CostUSD = trr.CostUSD
	trs.ServerVersions = addServerVersion(trs.ServerVersions, m.serverVersion)

	outputChunks, err := m.runUpdateTxn(ctx, op)
	if err != nil {
		logging.Errorf(ctx, "failed to update task %q: %s", taskID, err)
		return nil, status.Errorf(codes.Internal, "failed to update task %q", taskID)
	}
	if len(outputChunks) > 0 {
		for _, oc := range outputChunks {
			toPut = append(toPut, oc)
		}
	}
	if err := datastore.Put(ctx, toPut...); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to update task %q: %s", taskID, err)
	}

	return &UpdateTxnOutcome{Updated: true, TaskState: trs.State, MustStop: trr.Killing}, nil
}

// updateTxn performs the shared updates on task result entities for both
// task update and completion.
//
// Updates op.trr and op.trs in place, and return the new/updated TaskOutputChunk.
// updateTxn performs the shared updates on task result entities for both
// task update and completion.
//
// Updates op.trr and op.trs in place, and return the new/updated TaskOutputChunk.
func (m *managerImpl) runUpdateTxn(ctx context.Context, op *UpdateOp) ([]*model.TaskOutputChunk, error) {
	trr := op.trr
	trs := op.trs

	trr.Modified = op.now
	trr.CostUSD = max(trr.CostUSD, op.CostUSD)
	trr.ServerVersions = addServerVersion(trr.ServerVersions, m.serverVersion)

	trs.Modified = op.now
	trs.CostUSD = trr.CostUSD
	trs.ServerVersions = addServerVersion(trs.ServerVersions, m.serverVersion)

	if len(op.Output) == 0 {
		return nil, nil
	}

	outputChunks, stdoutChunks, err := op.updateOutput(ctx)
	if err != nil {
		return nil, err
	}

	trr.StdoutChunks = stdoutChunks
	trs.StdoutChunks = stdoutChunks

	return outputChunks, nil
}

func (op *UpdateOp) updateOutput(ctx context.Context) ([]*model.TaskOutputChunk, int64, error) {
	if len(op.Output) == 0 {
		return nil, 0, nil
	}

	return nil, 0, errors.New("not implemented yet")
}
