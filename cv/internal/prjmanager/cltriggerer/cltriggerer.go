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
	"sort"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
	"go.chromium.org/luci/common/retry"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/grpc/grpcutil"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/gerrit"
	"go.chromium.org/luci/cv/internal/gerrit/trigger"
	"go.chromium.org/luci/cv/internal/prjmanager"
	"go.chromium.org/luci/cv/internal/prjmanager/prjpb"
	"go.chromium.org/luci/cv/internal/run"
)

// Triggerer triggers given CLs.
type Triggerer struct {
	pmNotifier *prjmanager.Notifier
	gFactory   gerrit.Factory
}

// New creates a Triggerer.
func New(n *prjmanager.Notifier, gf gerrit.Factory) *Triggerer {
	v := &Triggerer{
		pmNotifier: n,
		gFactory:   gf,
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

// Schedule schedules a task for CQVoteTask.
func (tr *Triggerer) Schedule(ctx context.Context, t *prjpb.TriggeringCLsTask) error {
	cls := t.GetTriggeringCls()
	if len(cls) == 0 {
		return nil
	}
	var title strings.Builder
	fmt.Fprintf(&title, "%s/%s/%d-%d", t.GetLuciProject(), cls[0].GetOperationId(), len(cls), cls[0].GetClid())
	for _, cl := range cls[1:] {
		fmt.Fprintf(&title, ".%d", cl.GetClid())
	}

	return tr.pmNotifier.TasksBinding.TQDispatcher.AddTask(ctx, &tq.Task{
		Payload: t,
		Title:   title.String(),
		// Not allowed in a transaction
		DeduplicationKey: "",
	})
}

// trigger triggers the CLs.
func (tr *Triggerer) trigger(ctx context.Context, task *prjpb.TriggeringCLsTask) error {
	lPrj := task.GetLuciProject()
	for _, tcl := range task.GetTriggeringCls() {
		ctx = logging.SetFields(ctx, logging.Fields{"cl": tcl.GetClid()})

		outerErr := tr.gFactory.MakeMirrorIterator(ctx).RetryIfStale(func(opt grpc.CallOption) error {
			cl, ocl, pstate, err := loadEntities(ctx, lPrj, tcl)
			if err != nil {
				return transient.Tag.Apply(err)
			}
			// check if the vote request is still valid.
			if !isTriggeringCLValid(ctx, tcl, pstate) {
				return nil
			}
			gc, err := tr.gFactory.MakeClient(ctx, cl.Snapshot.GetGerrit().GetHost(), lPrj)
			if err != nil {
				return err
			}
			var msg string
			if ocl != nil {
				msg = fmt.Sprintf("Triggered by %s", ocl.ExternalID.MustURL())
			}
			_, err = gc.SetReview(ctx, &gerritpb.SetReviewRequest{
				Project:    cl.Snapshot.GetGerrit().GetInfo().GetProject(),
				Number:     cl.Snapshot.GetGerrit().GetInfo().GetNumber(),
				OnBehalfOf: tcl.GetTrigger().GetGerritAccountId(),
				RevisionId: "current",
				Notify:     gerritpb.Notify_NOTIFY_NONE,
				Labels: map[string]int32{
					trigger.CQLabelName: trigger.CQVoteByMode(run.Mode(tcl.GetTrigger().GetMode())),
				},
				Message: msg,
			}, opt)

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
		if outerErr != nil {
			return outerErr
		}
	}

	// TODO(ddoman): drop the TQ task, but notify PM for the failure.
	//
	// Returning a permanent error will just cause the TQ message
	// retried repeatedly until it exceeds the deadline. Instead,
	// this function should return nil and notify PM for the permanent
	// failure, so that PM can revoke the CQ vote on the origin CL.
	return nil
}

// isTriggeringCLValid returns true if a given TriggeringCL is still being
// tracked in the PState and the deadline hasn't exceeded yet.
func isTriggeringCLValid(ctx context.Context, tcl *prjpb.TriggeringCL, pstate *prjpb.PState) bool {
	now := clock.Now(ctx)
	if dl := tcl.GetDeadline().AsTime(); dl.Before(now) {
		logging.Infof(ctx, "TriggeringCL expired (deadline %s now %s", dl, now)
		return false
	}
	tracked := pstate.GetTriggeringCls()
	i := sort.Search(len(tracked), func(i int) bool {
		return tracked[i].GetClid() >= tcl.GetClid()
	})
	if i >= len(tracked) || tracked[i].GetClid() != tcl.GetClid() {
		// It's no longer tracked in the PState.
		logging.Infof(ctx, "TriggeringCL %q is longer trackd; skipping", tcl)
		return false
	}
	if tracked[i].GetOperationId() != tcl.GetOperationId() {
		// It's replaced by a new Vote work?
		logging.Infof(ctx, "The tracked TriggeringCL %q has different operation_id: %q", tracked[i], tcl)
		return false
	}
	return true
}

func makeDSFetchRetryFactory() retry.Factory {
	return transient.Only(func() retry.Iterator {
		return &retry.ExponentialBackoff{
			Limited: retry.Limited{
				Delay:   100 * time.Millisecond,
				Retries: -1, // unlimited
			},
			Multiplier: 2,
			MaxDelay:   8 * time.Second,
		}
	})
}

func loadEntities(ctx context.Context, project string, tcl *prjpb.TriggeringCL) (cl, originCL *changelist.CL, pstate *prjpb.PState, err error) {
	cls := []*changelist.CL{
		{ID: common.CLID(tcl.GetClid())},
		{ID: common.CLID(tcl.GetOriginClid())},
	}
	if tcl.GetOriginClid() == 0 {
		cls = cls[0:1]
	}
	err = retry.Retry(ctx, makeDSFetchRetryFactory(), func() error {
		return datastore.Get(ctx, cls)
	}, nil)
	if err != nil {
		return
	}
	cl = cls[0]
	if len(cls) > 1 {
		originCL = cls[1]
	}
	prj := &prjmanager.Project{ID: project}
	err = retry.Retry(ctx, makeDSFetchRetryFactory(), func() error {
		return datastore.Get(ctx, prj)
	}, nil)
	if err != nil {
		return
	}
	pstate = prj.State
	return
}
