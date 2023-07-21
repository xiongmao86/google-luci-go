// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package rdb

import (
	"context"
	"fmt"

	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/cv/internal/common"

	"go.chromium.org/luci/server/tq"
)

type Notifier struct {
	tqd *tq.Dispatcher
}

const notifierTaskClass = "rdb-notifier"

// NewNotifier creates a new Notifier, registering it to the given TQ dispatcher.
func NewNotifier(tqd *tq.Dispatcher) *Notifier {
	notifier := &Notifier{tqd}

	tqd.RegisterTaskClass(tq.TaskClass{
		ID:        notifierTaskClass,
		Prototype: &MarkInvocationSubmittedTask{},
		// TODO(yiwzhang): migrate this workflow to longops that works similar to post action
		// This reuses the bq-export instead of creating a new one for rdb-notifier
		// as they should both be migrated to longops.
		Queue: "bq-exporter",
		Quiet: true,
		Kind:  tq.Transactional,
		Handler: func(ctx context.Context, payload proto.Message) error {
			task := payload.(*MarkInvocationSubmittedTask)
			err := MarkInvocationSubmitted(ctx, task.GetHostname(), task.GetInvocation())
			return common.TQifyError(ctx, err)
		},
	})

	return notifier
}

// Schedule enqueues a task to mark the builds in the given run submitted to ResultDB.
func (n *Notifier) Schedule(ctx context.Context, hostname, invocation string) error {
	return n.tqd.AddTask(ctx, &tq.Task{
		Title:   fmt.Sprintf("%s:%s", hostname, invocation),
		Payload: &MarkInvocationSubmittedTask{Hostname: hostname, Invocation: invocation},
	})
}

// MarkInvocationSubmitted marks all builds under the given run submitted through ResultDB.
func MarkInvocationSubmitted(ctx context.Context, hostname, invocation string) error {
	// We cannot pre-create a ResutlDB Client at main.go or before the task is scheduled
	// because each Tryjob has its own ResultDB Host metadata from Buildbucket.
	prodClient, err := NewRecorderClient(ctx, hostname)
	if err != nil {
		return errors.Annotate(err, "failed to init recorder client").Tag(transient.Tag).Err()
	}

	if err = prodClient.MarkInvocationSubmitted(ctx, invocation); err != nil {
		return errors.Annotate(err, "failed to mark invocation submitted").Err()
	}

	return nil
}
