// Copyright 2023 The LUCI Authors.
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

package rdb

import (
	"context"

	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/server/tq"
)

type Notifier struct {
	tqd  *tq.Dispatcher
	rdbc *Client
}

// NewNotifier creates a new Notifier, registering it to the given TQ dispatcher.
func NewNotifier(tqd *tq.Dispatcher, rdbc *Client) *Notifier {
	notifier := &Notifier{tqd, rdbc}

	tqd.RegisterTaskClass(tq.TaskClass{
		ID:        "rdb-notifier",
		Prototype: &RdbMarkInvocationSubmittedTask{},
		Queue:     "rdb-notifier",
		// RDB Notify should be done in a transaction, because we need to
		// determine the associated builds with the submitted change.
		Quiet: true,
		Kind:  tq.Transactional,
		Handler: func(ctx context.Context, payload proto.Message) error {
			task := payload.(*RdbMarkInvocationSubmittedTask)
			ctx = logging.SetField(ctx, "run", task.GetRunId())
			err := MarkRunSubmitted(ctx, rdbc, common.RunID(task.GetRunId()))
			return common.TQifyError(ctx, err)
		},
	})

	return notifier
}

// Schedule enqueues a task to mark the builds in the given run submitted to ResultDB.
func (n *Notifier) Schedule(ctx context.Context, runID common.RunID) error {
	return n.tqd.AddTask(ctx, &tq.Task{
		Title:   string(runID),
		Payload: &RdbMarkInvocationSubmittedTask{RunId: string(runID)},
	})
}
