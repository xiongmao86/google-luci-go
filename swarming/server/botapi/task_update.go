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

package botapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/swarming/server/botsession"
	"go.chromium.org/luci/swarming/server/botsrv"
	"go.chromium.org/luci/swarming/server/model"
	"go.chromium.org/luci/swarming/server/tasks"
)

// TaskUpdateRequest is sent by the bot.
type TaskUpdateRequest struct {
	// Session is a serialized Swarming Bot Session proto.
	Session []byte `json:"session"`

	// TaskID is the TaskResultSummary packed key of the task to update.
	//
	// Required.
	TaskID string `json:"task_id"`

	// Performance stats
	// BotOverhead is the total overhead in seconds, summing overhead from all
	// sections defined below.
	BotOverhead float64 `json:"bot_overhead,omitempty"`
	// CacheTrimStats is stats of cache trimming before the dependency installations.
	CacheTrimStats model.OperationStats `json:"cache_trim_stats,omitempty"`
	// CIPDStats is stats of installing CIPD packages before the task.
	CIPDStats model.OperationStats `json:"cipd_stats,omitempty"`
	// IsolatedStats is stats of CAS operations, including CAS dependencies
	// download before the task and CAS uploading operation after the task.
	IsolatedStats IsolatedStats `json:"isolated_stats,omitempty"`
	// NamedCachesInstall is stats of named cache operations, including mounting
	// before the task and unmounting after the task.
	NamedCachesStats NamedCachesStats `json:"named_caches_stats,omitempty"`
	// CleanupStats is stats of work directory cleanup operation after the task.
	CleanupStats model.OperationStats `json:"cleanup_stats,omitempty"`

	// Task updates
	// CASOutputRoot is the digest of the output root uploaded to RBE-CAS.
	CASOutputRoot model.CASReference `json:"cas_output_root,omitempty"`
	// CIPDPins is resolved versions of all the CIPD packages used in the task.
	CIPDPins model.CIPDInput `json:"cipd_pins,omitempty"`
	// CostUSD is an approximate bot time cost spent executing this task.
	CostUSD float64 `json:"cost_usd,omitempty"`
	// Duration is the time spent in seconds for this task, excluding overheads.
	Duration float64 `json:"duration,omitempty"`
	// ExitCode is the task process exit code for tasks in COMPLETED state.
	ExitCode int64 `json:"exit_code,omitempty"`
	// HardTimeout is a bool on whether a hard timeout occurred.
	HardTimeout bool `json:"hard_timeout,omitempty"`
	// IOTimeout is a bool on whether an I/O timeout occurred.
	IOTimeout bool `json:"io_timeout,omitempty"`
	// Output is the data to append to the stdout content for the task.
	Output string `json:"output,omitempty"`
	// OutputChunkStart is the index of output in the stdout stream.
	OutputChunkStart int64 `json:"output_chunk_start,omitempty"`
	// Canceled is a bool on whether the task has been canceled at set up stage.
	//
	// It is set only for the case where the server receives a request to cancel
	// the task after a bot claims it but before the bot actually starts to run
	// it.
	// * If the server receives the cancel request before the task is claimed,
	//   the task will be ended with "CANCELED" state right away and no bot can
	//   claim it.
	// * If the server receives the cancel request after the bot starts to run
	//   the task, the bot will end the task gracefully and send a task update
	//   with `duration` set when it's done. The task will then be ended with
	//   "KILLED" state.
	//
	// Task in this case will be ended with "CANCELED" state as well.
	Canceled bool `json:"canceled,omitempty"`
}

// IsolatedStats is stats of CAS operations.
type IsolatedStats struct {
	// Download is stats of CAS dependencies download before the task.
	Download model.CASOperationStats `json:"download,omitempty"`
	// Upload is stats of CAS uploading operation after the task.
	Upload model.CASOperationStats `json:"upload,omitempty"`
}

// NamedCachesStats is stats of named cache operations.
type NamedCachesStats struct {
	// Install is stats of named cache mounting before the task.
	Install model.OperationStats `json:"install,omitempty"`
	// Uninstall is stats of named cache unmounting after the task.
	Uninstall model.OperationStats `json:"uninstall,omitempty"`
}

func (r *TaskUpdateRequest) ExtractSession() []byte { return r.Session }
func (r *TaskUpdateRequest) ExtractDebugRequest() any {
	rv := *r
	rv.Session = nil
	rv.Output = fmt.Sprintf("output len: %d, content redacted", len(rv.Output))
	return &rv
}

// TaskUpdateResponse is returned by the server.
type TaskUpdateResponse struct {
	// MustStop indicates whether the bot should stop the current task.
	MustStop bool `json:"must_stop"`

	// OK indicates whether the update was processed successfully.
	OK bool `json:"ok"`

	// Session is a serialized bot session proto.
	//
	// If not empty, contains the refreshed session.
	Session []byte `json:"session,omitempty"`
}

// TaskUpdate implements handler that collects task state updates.
//
// Called by bots to report the tasks they are running to server.
func (srv *BotAPIServer) TaskUpdate(ctx context.Context, body *TaskUpdateRequest, r *botsrv.Request) (botsrv.Response, error) {
	if body.TaskID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "task ID is required")
	}
	if r.CurrentTaskID != body.TaskID {
		return nil, status.Errorf(codes.InvalidArgument, "wrong task ID %q: the bot is not executing this task", body.TaskID)
	}
	reqKey, err := model.TaskIDToRequestKey(ctx, body.TaskID)
	if err != nil {
		// This should never happen, bot/claim should have validated the TaskID.
		return nil, status.Errorf(codes.FailedPrecondition, "invalid task ID %q", body.TaskID)
	}
	perfStats := calculatePerformanceStats(body)
	outputBytes := decodeOutput(ctx, body.Output)

	updateOp := &tasks.UpdateOp{
		RequestKey:       reqKey,
		BotID:            r.Session.BotId,
		PerformanceStats: perfStats,
		Canceled:         body.Canceled,
		CASOutputRoot:    body.CASOutputRoot,
		CIPDPins:         body.CIPDPins,
		CostUSD:          body.CostUSD,
		Duration:         body.Duration,
		ExitCode:         body.ExitCode,
		HardTimeout:      body.HardTimeout,
		IOTimeout:        body.IOTimeout,
		Output:           outputBytes,
		OutputChunkStart: body.OutputChunkStart,
		LifecycleTasks:   srv.lifecycleTasks,
		ServerVersion:    srv.version,
	}

	var outcome *tasks.UpdateTxnOutcome
	update := &model.BotInfoUpdate{
		BotID:         r.Session.BotId,
		EventDedupKey: fmt.Sprintf("%s-%d", body.TaskID, clock.Now(ctx).UnixNano()),
		Prepare: func(ctx context.Context, _ *model.BotInfo) (proceed bool, err error) {
			outcome, err = srv.taskWriteOp.UpdateTxn(ctx, updateOp)
			proceed = err == nil
			return
		},
		CallInfo: botCallInfo(ctx, &model.BotEventCallInfo{
			SessionID: r.Session.SessionId,
		}),
		CalculateEventType: func(ctx context.Context) model.BotEventType {
			return outcome.BotEventType
		},
	}

	if err := srv.submitUpdate(ctx, update); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to update the task: %s", err)
	}

	// Bump the session expiry.
	r.Session.DebugInfo = botsession.DebugInfo(ctx, srv.version)
	r.Session.Expiry = timestamppb.New(clock.Now(ctx).Add(botsession.Expiry))
	session, err := botsession.Marshal(r.Session, srv.hmacSecret)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "fail to marshal session proto: %s", err)
	}

	return &TaskUpdateResponse{
		MustStop: outcome.MustStop,
		OK:       true,
		Session:  session}, nil
}

func calculatePerformanceStats(body *TaskUpdateRequest) *model.PerformanceStats {
	if body.BotOverhead == 0 {
		return nil
	}
	return &model.PerformanceStats{
		BotOverheadSecs:      body.BotOverhead,
		CacheTrim:            body.CacheTrimStats,
		PackageInstallation:  body.CIPDStats,
		NamedCachesInstall:   body.NamedCachesStats.Install,
		NamedCachesUninstall: body.NamedCachesStats.Uninstall,
		IsolatedDownload:     body.IsolatedStats.Download,
		IsolatedUpload:       body.IsolatedStats.Upload,
		Cleanup:              body.CleanupStats,
	}
}

// decodeOutput decodes the base64 encoded output from the bot.
// If decoding fails, it attempts to encode the output as ASCII, replacing
// invalid characters.
func decodeOutput(ctx context.Context, output string) []byte {
	if output == "" {
		return nil
	}

	decoded, err := base64.StdEncoding.DecodeString(output)
	if err == nil {
		return decoded
	}

	logging.Errorf(ctx, "Failed to decode base64 output\n%s\n%q", err, output)

	// Attempt to encode as ASCII, replacing invalid characters.
	var replaced bytes.Buffer
	for _, b := range output {
		if b >= 0 && b <= 127 {
			replaced.WriteByte(byte(b))
		} else {
			replaced.WriteRune('?')
		}
	}

	return replaced.Bytes()
}
