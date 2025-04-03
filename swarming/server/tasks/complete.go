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
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/datastore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	apipb "go.chromium.org/luci/swarming/proto/api_v2"
	"go.chromium.org/luci/swarming/server/model"
	"go.chromium.org/luci/swarming/server/resultdb"
)

// CompleteOp represents an operation to complete a running task.
//
// Usually it's part of bot's task_update, but can also be used to abaondon
// a task.
//
// The actual transaction happens as part of the BotInfo update, see
// botapi/task_update.go.
type CompleteOp struct {
	// TaskRequest entity key.
	RequestKey *datastore.Key

	// ID of the bot completing the task.
	BotID string

	// Performance stats reported by the bot.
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

	// LifecycleTasks is used to emit TQ tasks related to Swarming task lifecycle.
	LifecycleTasks LifecycleTasks
	// ServerVersion is the current Swarming server version.
	ServerVersion string
	// ResultDBClientFactory can create a client to interact with ResultDB Recorder.
	ResultDBClientFactory resultdb.RecorderFactory
}

type CompleteTxnOutcome struct {
	// True if updated, false if the task cannot be performed, e.g. the task has
	// been completed.
	Updated bool

	// Task State after the update.
	TaskState apipb.TaskState

	trs *model.TaskResultSummary
}

// CompleteTxn updates the task and marks it as completed.
func (op *CompleteOp) CompleteTxn(ctx context.Context) (*UpdateTxnOutcome, error) {
	if !op.ToEndTask() {
		return nil, status.Errorf(codes.Internal, "the task update is not to end the task")
	}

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

	if !trs.IsActive() {
		if (trs.ExitCode.IsSet() && trs.ExitCode.Get() == *op.ExitCode) &&
			(trs.DurationSecs.IsSet() && trs.DurationSecs.Get() == *op.Duration) {
			// This could be a retry.
			return &UpdateTxnOutcome{Updated: false}, nil
		}
		// In the case that the task has been ended as "BOT_DIED" and the bot
		// comes back up to update it, since here the update is to complete
		// the task, we could just reject it.
		return nil, status.Errorf(codes.FailedPrecondition, "task %q is already completed", taskID)
	}

	toPut := []any{trs, trr}

	now := clock.Now(ctx)
	trr.Modified = now
	trr.Completed.Set(now)
	trr.CASOutputRoot = op.CASOutputRoot
	trr.CIPDPins = op.CIPDPins
	trr.CostUSD = max(trr.CostUSD, op.CostUSD)
	trr.ServerVersions = addServerVersion(trr.ServerVersions, op.ServerVersion)
	trr.DeadAfter.Unset()

	outputChunks, stdoutChunks, err := op.updateTaskOutput(trr)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to save output for task %q", taskID)
	}
	if len(outputChunks) > 0 {
		toPut = append(toPut, outputChunks...)
		trr.StdoutChunks = stdoutChunks
	}

	if op.PerformanceStats != nil {
		perfStatsV := *op.PerformanceStats
		perfStats := &perfStatsV
		perfStats.Key = model.PerformanceStatsKey(ctx, op.RequestKey)
		toPut = append(toPut, perfStats)
	}

	if op.Duration != nil {
		trr.DurationSecs.Set(*op.Duration)
	}

	// Set trr.State based on op.ExitCode first, it may be overridden later
	// if the task is in cancellation process or encounters timeouts.
	if op.ExitCode != nil {
		trr.State = apipb.TaskState_COMPLETED
		trr.ExitCode.Set(*op.ExitCode)
		trr.Failure = *op.ExitCode != 0
	}

	if trr.Killing {
		// A user requested to cancel the task while it was running.
		// Now the task has completed.
		trr.Killing = false

		switch {
		case op.Canceled:
			// The task is cancelled before the bot actually runs it, mark it as
			// CANCELED.
			trr.State = apipb.TaskState_CANCELED
			// Reset duration, exit_code since the task doesn't actually run.
			trr.ExitCode.Unset()
			trr.DurationSecs.Unset()
		case op.ExitCode != nil:
			// A user requested to cancel the task while it was running. And now
			// the task has been KILLED.
			trr.State = apipb.TaskState_KILLED
		default:
			// The task timed out while it's in cancellation process.
			// The Killing bit has been reset, leave the rest to the timeout
			// handling code.
		}
	}

	if (op.HardTimeout || op.IOTimeout) && trr.State == apipb.TaskState_RUNNING {
		trr.State = apipb.TaskState_TIMED_OUT
		setExitCodeAndDurationFallbacks(trr, now)
		trr.Failure = true
	}

	// Copy the common fields from trr to trs, and update other fields.
	trsServerVers := addServerVersion(trs.ServerVersions, op.ServerVersion)
	trs.TaskResultCommon = trr.TaskResultCommon
	// Do not copy trr.ServerVersions, these entities may be touched by
	// different versions.
	trs.ServerVersions = trsServerVers
	trs.CostUSD = trr.CostUSD

	if err := datastore.Put(ctx, toPut...); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to save task %q: %s", taskID, err)
	}

	return &UpdateTxnOutcome{Updated: true, TaskState: trs.State, trs: trs}, nil
}

// FinishCompleteTxn is called after CompleteTxn transaction lands.
func (op *CompleteOp) FinishCompleteTxn(ctx context.Context, outcome *UpdateTxnOutcome) {
	if !outcome.Updated {
		return
	}
	onTaskCompleted(ctx, outcome.trs)
}

func (op *CompleteOp) ToEndTask() bool {
	return op.ExitCode != nil || op.Canceled || op.HardTimeout || op.IOTimeout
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
