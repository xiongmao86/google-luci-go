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
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/swarming/server/botsrv"
	"go.chromium.org/luci/swarming/server/model"
)

// TaskUpdateRequest is sent by the bot.
type TaskUpdateRequest struct {
	// Session is a serialized Swarming Bot Session proto.
	Session []byte `json:"session"`

	// TaskID is the TaskResultSummary packed key of the task to update.
	//
	// Required.
	TaskID string `json:"task_id"`

	// Bot performance stats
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
	// Duration is how long the task process was running.
	Duration float64 `json:"duration,omitempty"`
	// ExitCode is the task process exit code for tasks in COMPLETED state.
	ExitCode int32 `json:"exit_code,omitempty"`
	// HardTimeout is a bool on whether a hard timeout occured.
	HardTimeout bool `json:"hard_timeout,omitempty"`
	// IOTimeout is a bool on whether an I/O timeout occured.
	IOTimeout bool `json:"io_timeout,omitempty"`
	// Output is the data to append to the stdout content for the task.
	Output string `json:"output,omitempty"`
	// OutputChunkStart is the index of output in the stdout stream.
	OutputChunkStart int64 `json:"output_chunk_start,omitempty"`
}

// IsolatedStats is stats of CAS operations, including CAS dependencies
// download before the task and CAS uploading operation after the task.
type IsolatedStats struct {
	// Download is stats of CAS dependencies download before the task.
	Download model.CASOperationStats `json:"download,omitempty"`
	// Upload is stats of CAS uploading operation after the task.
	Upload model.CASOperationStats `json:"upload,omitempty"`
}

// NamedCachesInstall is stats of named cache operations, including mounting
// before the task and unmounting after the task.
type NamedCachesStats struct {
	// Install is stats of named cache mounting before the task.
	Install model.OperationStats `json:"install,omitempty"`
	// Uninstall is stats of named cache unmounting after the task.
	Uninstall model.OperationStats `json:"uninstall,omitempty"`
}

func (r *TaskUpdateRequest) ExtractSession() []byte { return r.Session }
func (r *TaskUpdateRequest) ExtractDebugRequest() any {
	return &TaskUpdateRequest{
		Session: nil,
		TaskID:  r.TaskID,
	}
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
	Session string `json:"session,omitempty"`
}

// TaskUpdate implements handler that collects task state updates.
//
// Uses optional "TaskID" route parameter with the task being worked on by
// the bot.
//
// TODO: Doc, implement.
func (srv *BotAPIServer) TaskUpdate(ctx context.Context, body *TaskUpdateRequest, r *botsrv.Request) (botsrv.Response, error) {
	return nil, status.Errorf(codes.Unimplemented, "not implemented yet")
}
