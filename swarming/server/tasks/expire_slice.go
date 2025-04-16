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

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/swarming/server/cfg"
	"go.chromium.org/luci/swarming/server/model"
)

type ExpireSliceOp struct {
	// Request is the task's TaskRequest entity.
	Request *model.TaskRequest
	// TaskToRunKey is the key of TaskToRun to expire (identifies the slice).
	TaskToRunKey *datastore.Key
	// Reason is the reason the slice is marked as expired.
	Reason ExpireReason
	// Details is the details of the reason.
	Details string
	// CulpritBotID is the bot that is likely responsible for BOT_INTERNAL_ERROR,
	// if known.
	CulpritBotID string
	// Config is a snapshot of the server configuration.
	Config *cfg.Config
}

// Reason is the reason the slice is marked as expired.
type ExpireReason string

const (
	ReasonUnspecified ExpireReason = ""
	NoResource        ExpireReason = "no_resource"        // no bots alive that match the requested dimensions
	PermissionDenied  ExpireReason = "permission_denied"  // no access to the RBE instance
	InvalidArgument   ExpireReason = "invalid_argument"   // RBE didn't like something about the reservation
	BotInternalError  ExpireReason = "bot_internal_error" // the bot picked up the reservation and then died
	Expired           ExpireReason = "expired"            // the scheduling deadline exceeded
)

// ExpireSliceTxn is called inside a transaction to mark the task slice as expired
// if it's still pending.
//
// If the task has more slices, enqueues the next slice. Otherwise marks the
// whole task as expired by updating TaskResultSummary.
func (m *managerImpl) ExpireSliceTxn(ctx context.Context, op *ExpireSliceOp) error {
	// (Request is got out of transaction, same as the validation on the parameters)
	//
	// get tasktorun, check status (repeatable), get taskresultsummary
	// consume curent to run,
	// create a new torun if there's more slice
	// 		upate taskresultsummary to track new torun (change CurrentTaskSlice )
	// enqueue now torun to rbe
	// otherwise expire the whole task - post complete task updates
	// (the whole operation is on pending task/slice, there's no run result)
	// trs := &model.TaskResultSummary{
	// 	Key: model.TaskResultSummaryKey(ctx, op.Request.Key),
	// }
	// ttr := &model.TaskToRun{}
	return errors.New("not implemented")
}
