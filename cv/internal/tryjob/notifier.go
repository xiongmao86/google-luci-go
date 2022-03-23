// Copyright 2022 The LUCI Authors.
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

package tryjob

import (
	"context"
	"fmt"

	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/cv/internal/common"
)

const CancelStaleTaskClass = "cancel-stale-tryjobs"

type Notifier struct {
	tqd                *tq.Dispatcher
	cancelStaleHandler tq.Handler
}

func NewNotifier(tqd *tq.Dispatcher) *Notifier {
	n := &Notifier{tqd: tqd}
	n.tqd.RegisterTaskClass(tq.TaskClass{
		ID:        CancelStaleTaskClass,
		Prototype: &CancelStaleTryjobsTask{},
		Queue:     "cancel-stale-tryjobs",
		Kind:      tq.Transactional,
		Handler: func(ctx context.Context, payload proto.Message) error {
			if n.cancelStaleHandler == nil {
				panic(fmt.Errorf("unbound handler for %s, forgot to create a cancellator?", CancelStaleTaskClass))
			}
			return n.cancelStaleHandler(ctx, payload)
		},
	})
	return n
}

func (n *Notifier) NotifyCancelStale(ctx context.Context, clid common.CLID, prevMinEquivalentPatchset, currentMinEquivalentPatchset int32) error {
	if prevMinEquivalentPatchset < currentMinEquivalentPatchset {
		err := n.tqd.AddTask(ctx, &tq.Task{
			Payload: &CancelStaleTryjobsTask{
				Clid:                     int64(clid),
				PreviousMinEquivPatchset: prevMinEquivalentPatchset,
				CurrentMinEquivPatchset:  currentMinEquivalentPatchset,
			},
		})
		if err != nil {
			return errors.Annotate(err, "failed to schedule task to cancel stale tryjobs for CLID %d", clid).Tag(transient.Tag).Err()
		}
	}
	return nil
}

func (n *Notifier) RegisterCancelHandler(h tq.Handler) {
	if n.cancelStaleHandler != nil {
		panic("Cannot override tq handler")
	}
	n.cancelStaleHandler = h
}
