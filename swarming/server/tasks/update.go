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
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/datastore"

	apipb "go.chromium.org/luci/swarming/proto/api_v2"
	"go.chromium.org/luci/swarming/server/model"
)

// UpdateOp represents an operation of a bot updating the task it's running.
//
// The actual transaction happens as part of the BotInfo update, see
// botapi/task_update.go.
type UpdateOp struct {
	// TaskRequest entity key.
	RequestKey *datastore.Key

	// ID of the bot sending the task update.
	BotID string

	Output []byte
	// OutputChunkStart is the index of output in the stdout stream.
	OutputChunkStart int64

	// ServerVersion is the current Swarming server version.
	ServerVersion string
}

type UpdateTxnOutcome struct {
	// True if updated, false if the task cannot be performed, e.g. the task has
	// been completed.
	Updated bool

	// True if a user has canceled the task.
	Killing bool

	// Task State after the update.
	TaskState apipb.TaskState

	// True if the bot must stop running the task.
	MustStop bool

	trs *model.TaskResultSummary
}

func updateTaskOutput(trr *model.TaskRunResult, output []byte, outputChunkStart int64) ([]any, int64, error) {
	if len(output) == 0 {
		return nil, 0, nil
	}

	return nil, 0, errors.New("not implemented yet")

}
