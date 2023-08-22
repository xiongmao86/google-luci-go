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

package cltriggerer

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/data/caching/lazyslot"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/grpc/grpcutil"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/gerrit"
	"go.chromium.org/luci/cv/internal/prjmanager"
	"go.chromium.org/luci/cv/internal/prjmanager/prjpb"
)

// Triggerer triggers given CLs.
type Triggerer struct {
	pmNotifier    *prjmanager.Notifier
	tclsByProject map[string]*lazyslot.Slot
}

// New creates a Triggerer.
func New(n *prjmanager.Notifier) *Triggerer {
	v := &Triggerer{
		pmNotifier:    n,
		tclsByProject: make(map[string]*lazyslot.Slot, 8),
	}
	n.TasksBinding.TriggerProjectCL.AttachHandler(
		func(ctx context.Context, payload proto.Message) error {
			task := payload.(*prjpb.TriggeringCLsTask)
			ctx = logging.SetFields(ctx, logging.Fields{
				"project": task.GetLuciProject(),
			})
			return common.TQifyError(ctx,
				errors.Annotate(v.trigger(ctx, task), "triggerer.trigger").Err())
		},
	)
	return v
}

// RefreshIntervalForTriggeringCLs is the least duration that has to be passed
// before Triggerer refreshes the cached TriggeringCLs from the PState.
const RefreshIntervalForTriggeringCLs = 2 * time.Second

// isValid returns true if a given TriggeringCL is still being tracked
// in the PState.
func (tr *Triggerer) isValid(ctx context.Context, project string, tcl *prjpb.TriggeringCL) (bool, error) {
	var slot *lazyslot.Slot
	var ok bool
	if slot, ok = tr.tclsByProject[project]; !ok {
		slot = &lazyslot.Slot{}
		tr.tclsByProject[project] = slot
	}
	// cache the map for 2 secs.
	tclMap, err := slot.Get(ctx, func(_ any) (any, time.Duration, error) {
		var exp time.Duration
		prj := &prjmanager.Project{ID: project}
		if err := datastore.Get(ctx, prj); err != nil {
			return nil, exp, err
		}
		tcls := prj.State.GetTriggeringCls()
		if len(tcls) == 0 {
			return nil, exp, nil
		}
		ret := make(map[int64]struct{}, len(tcls))
		for _, t := range tcls {
			ret[t.GetClid()] = struct{}{}
		}
		return ret, RefreshIntervalForTriggeringCLs, nil
	})
	if err != nil {
		return false, err
	}
	if tclMap == nil {
		return false, nil
	}
	_, yes := tclMap.(map[int64]struct{})[tcl.GetClid()]
	return yes, nil
}

// Schedule schedules a task for CQVoteTask.
func (tr *Triggerer) Schedule(ctx context.Context, t *prjpb.TriggeringCLsTask) error {
	return tr.pmNotifier.TasksBinding.TQDispatcher.AddTask(ctx, &tq.Task{
		Payload: t,
		Title:   fmt.Sprintf("%s/%s", t.GetLuciProject(), t.GetOperationId()),
		// Not allowed in a transaction
		DeduplicationKey: "",
	})
}

// trigger triggers the CLs.
func (tr *Triggerer) trigger(ctx context.Context, task *prjpb.TriggeringCLsTask) error {
	for _, tcl := range task.GetTriggeringCls() {
		ctx = logging.SetFields(ctx, logging.Fields{"cl": tcl.GetClid()})
		retry.Retry(ctx, tr.makeTriggerRetryFactory(), func() error {
			switch yes, err := tr.isValid(tcl); {
			case err != nil:
				return errors.Annotate(err, "Triggerer.isValid").Tag(transient.Tag).Err()
			case !yes:
				logging.Debugf(ctx, "skippinng; the TriggeringCL is no longer tracked in the PState")
				continue
			}
			switch _, err := gc.SetReview(ctx, req, opt); grpcutil.Code(err) {
			case codes.OK:
				return nil
			case codes.PermissionDenied:
				// This is a permanent error which shouldn't be retried.
				return err
			case codes.NotFound:
				// This is known to happen on new CLs or on recently created revisions.
				return gerrit.ErrStaleData
			default:
				err = gerrit.UnhandledError(ctx, err, "Gerrit.SetReview")
				return err
			}
		}, nil)

		tr.vote(ctx, tcl)
	}

	return nil
}
