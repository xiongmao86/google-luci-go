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
	"math"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/common/sync/parallel"

	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/grpc/grpcutil"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/run"

	"go.chromium.org/luci/server/tq"
)

type Notifier struct {
	tqd     *tq.Dispatcher
	retries int
}

const notifierTaskClass = "rdb-notifier"

var backoffPolicy = []int{}

// NewNotifier creates a new Notifier, registering it to the given TQ dispatcher.
func NewNotifier(tqd *tq.Dispatcher, retries int, clientFactory RecorderClientFactory) *Notifier {
	notifier := &Notifier{tqd, retries}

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
			err := MarkInvocationSubmitted(ctx, clientFactory, common.RunID(task.GetRunId()), retries)
			return common.TQifyError(ctx, err)
		},
	})

	return notifier
}

// Schedule enqueues a task to mark the builds in the given run submitted to ResultDB.
func (n *Notifier) Schedule(ctx context.Context, id common.RunID) error {
	return n.tqd.AddTask(ctx, &tq.Task{
		Title:   string(id),
		Payload: &MarkInvocationSubmittedTask{RunId: string(id)},
	})
}

// MarkInvocationSubmitted marks all builds under the given run submitted through ResultDB.
func MarkInvocationSubmitted(ctx context.Context, clientFactory RecorderClientFactory, id common.RunID, retries int) error {
	r := &run.Run{ID: id}
	// Verify that the run exists.
	switch err := datastore.Get(ctx, r); {
	case err == datastore.ErrNoSuchEntity:
		// no action to take if the run doesn't exist.
		return nil
	case err != nil:
		return errors.Annotate(err, "failed to fetch Run").Tag(transient.Tag).Err()
	}

	taskGenerator := func(work chan<- func() error) {
		// Redeclare ctx so it can be accessed by function closure.
		ctx, retries := ctx, retries
		for _, exec := range r.Tryjobs.GetState().GetExecutions() {
			for _, attempt := range exec.GetAttempts() {
				rdb := attempt.GetResult().GetBuildbucket().GetInfra().GetResultdb()
				if rdb.GetHostname() == "" || rdb.GetInvocation() == "" {
					continue
				}

				// Run with exponential backoff up to 5 minutes (8 retry attempts, 4 min. 15 seconds) for Transient errors.
				work <- func() error {
					lastError := error(nil)
					success := false
					for i := 0; i < retries; i++ {
						time.Sleep(time.Duration(math.Pow(2, float64(i))) * time.Second)

						client, err := clientFactory.MakeClient(ctx, rdb.GetHostname())
						if err != nil {
							lastError = errors.Annotate(err, "failed to init recorder client").Tag(transient.Tag).Err()
							continue
						}

						if err := client.MarkInvocationSubmitted(ctx, rdb.GetInvocation()); err != nil {
							switch grpcutil.Code(err) {
							case codes.PermissionDenied, codes.InvalidArgument:
								// RPC will return Permission Denied if the invocation does not exist.
								// Terminate early without retry.
								e := errors.Annotate(err, "failed to mark invocation %s submitted", rdb.GetInvocation()).Err()
								common.LogError(ctx, e)
								return e
							default:
								lastError = errors.Annotate(err, "failed to mark invocation submitted").Tag(transient.Tag).Err()
								continue
							}
						}

						success = true
					}
					if !success {
						return lastError
					}
					return nil
				}
			}
		}
	}

	if err := parallel.WorkPool(10, taskGenerator); err != nil {
		return err
	}

	return nil
}
