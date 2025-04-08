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

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/filter/txndefer"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/auth/realms"
	"go.chromium.org/luci/server/tq"

	apipb "go.chromium.org/luci/swarming/proto/api_v2"
	"go.chromium.org/luci/swarming/server/model"
	"go.chromium.org/luci/swarming/server/notifications"
	"go.chromium.org/luci/swarming/server/tasks/taskspb"
)

// CompleteOp represents an operation to complete a running task.
//
// The actual transaction happens as part of the BotInfo update, see
// botapi/task_update.go.
type CompleteOp struct {
	// TaskRequest entity key.
	RequestKey *datastore.Key

	// BotID is ID of the bot completing the task.
	BotID string

	// PerformanceStats is performance stats reported by the bot.
	PerformanceStats *model.PerformanceStats

	// Updates of the ask.
	// Canceled is a bool on whether the task has been canceled at set up stage.
	Canceled bool
	// TODO: add fields to handle other type of task completion, e.g. abandon a task.

	// CASOutputRoot is the digest of the output root uploaded to RBE-CAS.
	CASOutputRoot model.CASReference
	// CIPDPins is resolved versions of all the CIPD packages used in the task.
	CIPDPins model.CIPDInput
	// CostUSD is an approximate bot time cost spent executing this task.
	CostUSD float64
	// Duration is the time spent in seconds for this task, excluding overheads.
	Duration *float64
	// ExitCode is the task process exit code for tasks in COMPLETED state.
	ExitCode *int64
	// HardTimeout is a bool on whether a hard timeout occurred.
	HardTimeout bool
	// IOTimeout is a bool on whether an I/O timeout occurred.
	IOTimeout bool
	// Output is the data to append to the stdout content for the task.
	Output []byte
	// OutputChunkStart is the index of output in the stdout stream.
	OutputChunkStart int64
}

type CompleteTxnOutcome struct {
	// Updated is a bool on whether the update is performed.
	// True if updated, false if the update cannot be performed, e.g. the task
	// has been completed.
	Updated bool

	// BotEventType is the bot event type determined by the task completion
	// outcome.
	BotEventType model.BotEventType
}

// CompleteTxn updates the task and marks it as completed.
func (m *managerImpl) CompleteTxn(ctx context.Context, op *CompleteOp) (*CompleteTxnOutcome, error) {
	taskID := model.RequestKeyToTaskID(op.RequestKey, model.AsRunResult)
	tr := &model.TaskRequest{Key: op.RequestKey}
	trs := &model.TaskResultSummary{Key: model.TaskResultSummaryKey(ctx, op.RequestKey)}
	trr := &model.TaskRunResult{Key: model.TaskRunResultKey(ctx, op.RequestKey)}
	toGet := []any{tr, trs, trr}
	var bt *model.BuildTask
	if tr.HasBuildTask {
		bt = &model.BuildTask{Key: model.BuildTaskKey(ctx, op.RequestKey)}
		toGet = append(toGet, bt)
	}
	switch err := datastore.Get(ctx, toGet); {
	case errors.Is(err, datastore.ErrNoSuchEntity):
		return nil, status.Errorf(codes.NotFound, "task %q not found", taskID)
	case err != nil:
		return nil, status.Errorf(codes.Internal, "failed to get task %q: %s", taskID, err)
	}

	if trr.BotID != op.BotID {
		return nil, status.Errorf(codes.InvalidArgument, "task %q is not running by bot %q", taskID, op.BotID)
	}

	newState := op.calculateState(trr)
	if !trs.IsActive() {
		if newState != trs.State {
			return nil, status.Errorf(codes.FailedPrecondition, "task %q is already completed", taskID)
		}
		if op.ExitCode != nil {
			if trs.ExitCode.IsSet() && trs.ExitCode.Get() != *op.ExitCode {
				return nil, status.Errorf(codes.FailedPrecondition, "task %q is already completed", taskID)
			}
			if trs.DurationSecs.IsSet() && op.Duration != nil && trs.DurationSecs.Get() != *op.Duration {
				return nil, status.Errorf(codes.FailedPrecondition, "task %q is already completed", taskID)
			}
			// State, exit_code and duration all match, this is a retry.
			return &CompleteTxnOutcome{Updated: false}, nil
		}
		// Should be a retry of an abnormal task completion, e.g. timed_out.
		return &CompleteTxnOutcome{Updated: false}, nil
	}

	toPut := []any{trs, trr}

	now := clock.Now(ctx).UTC()
	trr.Completed.Set(now)

	// StdoutChunks, CostUSD, Modified are updated here.
	commonUpdates := &UpdateOp{
		RequestKey:       op.RequestKey,
		BotID:            op.BotID,
		CostUSD:          op.CostUSD,
		Output:           op.Output,
		OutputChunkStart: op.OutputChunkStart,
		trr:              trr,
		trs:              trs,
		now:              now,
	}
	outputChunks, err := m.updateTxn(ctx, commonUpdates)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to save output for task %q", taskID)
	}
	if len(outputChunks) > 0 {
		for _, oc := range outputChunks {
			toPut = append(toPut, oc)
		}
	}

	trr.State = newState
	trr.Killing = false
	if op.Duration != nil {
		trr.DurationSecs.Set(*op.Duration)
	}
	if op.ExitCode != nil {
		trr.ExitCode.Set(*op.ExitCode)
		trr.Failure = *op.ExitCode != 0
	}
	if newState == apipb.TaskState_TIMED_OUT {
		setExitCodeAndDurationFallbacks(trr, now)
		trr.Failure = true
	}
	if newState == apipb.TaskState_CANCELED {
		// Reset duration, exit_code since the task doesn't actually run.
		trr.ExitCode.Unset()
		trr.DurationSecs.Unset()
	}

	trr.CASOutputRoot = op.CASOutputRoot
	trr.CIPDPins = op.CIPDPins
	trr.DeadAfter.Unset()

	if op.PerformanceStats != nil {
		perfStatsV := *op.PerformanceStats
		perfStats := &perfStatsV
		perfStats.Key = model.PerformanceStatsKey(ctx, op.RequestKey)
		toPut = append(toPut, perfStats)
	}

	// Copy the common fields from trr to trs, and update other fields.
	trsServerVers := addServerVersion(trs.ServerVersions, m.serverVersion)
	trs.TaskResultCommon = trr.TaskResultCommon
	// Do not copy trr.ServerVersions, these entities may be touched by
	// different versions.
	trs.ServerVersions = trsServerVers

	if err := datastore.Put(ctx, toPut...); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to save task %q: %s", taskID, err)
	}

	// finalize resultdb invocation
	if trs.ResultDBInfo.Hostname != "" {
		project, _ := realms.Split(trs.RequestRealm)
		client, err := m.rdb.MakeClient(ctx, trs.ResultDBInfo.Hostname, project)
		if err != nil {
			logging.Errorf(ctx, "failed to create resultdb client to finalize invocation for task %q: %s", taskID, err)
			return nil, status.Errorf(codes.Internal, "failed to create resultdb client")
		}
		err = client.FinalizeInvocation(ctx, trs.ResultDBInfo.Invocation, tr.ResultDBUpdateToken)
		if err != nil {
			return nil, err
		}
	}

	// pubsub notification and update BuildTask
	if err := notifications.SendOnTaskUpdate(ctx, m.disp, tr, trs); err != nil {
		logging.Errorf(ctx, "failed to enqueue pubsub notification tasks for completing %q: %s", taskID, err)
		return nil, status.Errorf(codes.Internal, "failed to create resultdb client")
	}

	// Cancel Child tasks
	err = m.disp.AddTask(ctx, &tq.Task{
		Payload: &taskspb.CancelChildrenTask{
			TaskId: taskID,
		},
	})
	if err != nil {
		logging.Errorf(ctx, "failed to enqueue child cancellation task for completing %q: %s", taskID, err)
		return nil, status.Errorf(codes.Internal, "failed to enqueue child cancellation task for completing %q", taskID)
	}

	botEventType, err := calculateBotEventType(trs.State)
	if err != nil {
		logging.Errorf(ctx, "failed to calculate bot event type for completing %q: %s", taskID, err)
		return nil, status.Errorf(codes.Internal, "failed to calculate bot event type for completing %q", taskID)
	}

	// Report metrics in case the transaction actually lands.
	txndefer.Defer(ctx, func(ctx context.Context) {
		onTaskCompleted(ctx, trs)
	})

	return &CompleteTxnOutcome{Updated: true, BotEventType: botEventType}, nil
}

func (op *CompleteOp) calculateState(trr *model.TaskRunResult) apipb.TaskState {
	switch {
	case op.Canceled:
		return apipb.TaskState_CANCELED
	case trr.Killing && op.ExitCode != nil:
		return apipb.TaskState_KILLED
	case op.HardTimeout || op.IOTimeout:
		return apipb.TaskState_TIMED_OUT
	case op.ExitCode != nil:
		return apipb.TaskState_COMPLETED
	default:
		return apipb.TaskState_RUNNING
	}
}

func (op *CompleteOp) updateTaskOutput(trr *model.TaskRunResult) ([]any, int64, error) {
	if len(op.Output) == 0 {
		return nil, 0, nil
	}

	return nil, 0, errors.New("not implemented yet")

}

func setExitCodeAndDurationFallbacks(trr *model.TaskRunResult, now time.Time) {
	if !trr.ExitCode.IsSet() {
		trr.ExitCode.Set(-1)
	}
	if !trr.DurationSecs.IsSet() {
		trr.DurationSecs.Set(now.Sub(trr.Started.Get()).Seconds())
	}
}

func addServerVersion(versions []string, newVersion string) []string {
	versionSet := stringset.NewFromSlice(versions...)
	versionSet.Add(newVersion)
	return versionSet.ToSortedSlice()
}

func calculateBotEventType(taskState apipb.TaskState) (model.BotEventType, error) {
	switch taskState {
	case apipb.TaskState_COMPLETED,
		apipb.TaskState_TIMED_OUT,
		apipb.TaskState_CANCELED:
		return model.BotEventTaskCompleted, nil
	case apipb.TaskState_KILLED:
		return model.BotEventTaskKilled, nil
	default:
		return "", errors.Reason("unexpected task state %s", taskState.String()).Err()
	}
}
