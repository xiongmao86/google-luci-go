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

	"go.chromium.org/luci/swarming/server/model"
)

// AbandonOp represents an operation of a bot abandoning a task.
//
// This happens if the bot dies midway through task execution.
type AbandonOp struct {
	// Request is the TaskRequest of the task being abandoned.
	Request *model.TaskRequest
	// BotID is the bot that abandons the task.
	BotID string
}

// AbandonOpOutcome is returned by AbandonTxn.
type AbandonOpOutcome struct {
	// Nothing for now.
}

// AbandonTxn runs the transactional logic to finalize the abandoned task.
func (m *managerImpl) AbandonTxn(ctx context.Context, op *AbandonOp) (*AbandonOpOutcome, error) {
	if !m.allowAbandoningTasks {
		return nil, nil
	}
	// TODO
	return nil, nil
}
