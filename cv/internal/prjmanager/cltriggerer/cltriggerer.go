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

	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/gerrit"
	"go.chromium.org/luci/cv/internal/prjmanager"
	"go.chromium.org/luci/cv/internal/prjmanager/prjpb"
)

// Triggerer votes the CQ label to trigger the Run.
type Triggerer struct {
	pmNotifier *prjmanager.Notifier
	gFactory   gerrit.Factory
	clUpdater  clUpdater
}

// clUpdater is a subset of the *changelist.Updater.
type clUpdater interface {
	Schedule(context.Context, *changelist.UpdateCLTask) error
}

// New creates a Triggerer.
func New(n *prjmanager.Notifier, g gerrit.Factory, u clUpdater) *Triggerer {
	v := &Triggerer{
		pmNotifier: n,
		gFactory:   g,
		clUpdater:  u,
	}
	n.TasksBinding.TriggerProjectCL.AttachHandler(
		func(ctx context.Context, payload proto.Message) error {
			task := payload.(*prjpb.TriggerCLTask)
			ctx = logging.SetFields(ctx, logging.Fields{
				"project": task.GetLuciProject(),
				"cl":      task.GetTriggerCl().GetClid(),
			})
			return common.TQifyError(ctx,
				errors.Annotate(v.vote(ctx, task), "triggerer.vote").Err())
		},
	)
	return v
}

// Schedule schedules a task for CQVoteTask.
func (tr *Triggerer) Schedule(ctx context.Context, t *prjpb.TriggerCLTask) error {
	return tr.pmNotifier.TasksBinding.TQDispatcher.AddTask(ctx, &tq.Task{
		Payload: t,
		Title: fmt.Sprintf("%s/%d/%s",
			t.GetLuciProject(), t.GetTriggerCl().GetClid(), t.GetTriggerCl().GetOperationId()),
		// Not allowed in a transaction
		DeduplicationKey: "",
	})
}

// vote votes the CQ label.
func (tr *Triggerer) vote(ctx context.Context, task *prjpb.TriggerCLTask) error {
	/*requestedCL := task.Detail.GetGerrit()
	gc, err := tr.gFactory.MakeClient(ctx, requestedCL.GetHost(), task.GetLuciProject())
	if err != nil {
		return err
	}*/
	/*
		// Only full-run is supported.
		if task.GetRunMode() != run.FullRun {
			panic(fmt.Errorf("Triggerer.vote: unsupported mode %q", task.GetRunMode()))
		}
		latestCL := &changelist.CL{ID: common.CLID(task.GetClid())}
		if err := datastore.Get(ctx, lastestCL); err != nil {
			return errors.Annotate(err, "failed to load CL").Tag(transient.Tag).Err()
		}

		// Skip, if the CL has been submitted or abandoned.
		if latestCL.IsSubmitted() {
			logging.Infof(ctx, "Triggerer.vote: skipping the task; the CL was already submitted")
			return tr.pmNotifier.Poke(ctx)
		}
		if latestCL.IsAbandoned() {
			logging.Infof(ctx, "Triggerer.vote: skipping the task; the CL was already submitted")
			return tr.pmNotifier.Poke(ctx)
		}

		// If it's no longer the latest patchset, then skip the task, and notify
		// the component for re-evaluation.
		if requestedCL.GetPatchset() != latestCL.GetPatchset() {
			logging.Infof(ctx, "Triggerer.vote: patchset(%d( is no longer the latest(%d)",
				requestedCL.GetPatchset(), latestCL.GetPatchset())
			return tr.pmNotifier.Poke(ctx)
		}

		// Silently skip if the CL has the vote already.
		if latestCL.GetInfo().GetLabels[trigger.CQLabelName] {
		}

		// If not, a new patchset has been uploaded. The component triager should
		// have enqueued a separate trigger task for the new patchset.

		// ensure that the latest patchset has no idea
		outerErr := tr.gFactory.MakeMirrorIterator(ctx).RetryIfStale(func(opt grpc.CallOption) error {
			_, err = gc.SetReview(ctx, req, opt)
			switch grpcutil.Code(err) {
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
		})
		switch {
		case err != nil:
			return errors.Annotate(err, "failed to call Gerrit.SetReview").Err()
		case outerErr != nil:
			// Shouldn't happen, unless MirrorIterator itself errors out for some
			// reason.
			return outerErr
		default:
			return nil
		}*/
	return nil
}
