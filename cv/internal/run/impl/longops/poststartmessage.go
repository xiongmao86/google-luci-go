// Copyright 2021 The LUCI Authors.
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

package longops

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/common/sync/parallel"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/grpc/grpcutil"

	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/gerrit"
	"go.chromium.org/luci/cv/internal/gerrit/botdata"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/eventpb"
	"go.chromium.org/luci/cv/internal/usertext"
)

// staleCLAgeThreshold controls when CV should fetch latest Gerrit info before
// trying to post the starting message.
//
// Large values increase the chance of duplicate starting messages,
// while low values increase load on Gerrit.
const staleCLAgeThreshold = 10 * time.Second

// PostStartMessageOp posts a start message on each of the Run CLs.
//
// PostStartMessageOp is a single-use object.
type PostStartMessageOp struct {
	// All public fields must be set.

	*Base
	GFactory gerrit.Factory
	Env      *common.Env

	// These private fields are set internally as implementation details.

	rcls       []*run.RunCL
	cfg        *prjcfg.ConfigGroup
	botdataCLs []botdata.ChangeID
}

// Do actually posts the start messages.
func (op *PostStartMessageOp) Do(ctx context.Context) (*eventpb.LongOpCompleted, error) {
	op.assertCalledOnce()

	if op.IsCancelRequested() {
		return &eventpb.LongOpCompleted{Cancelled: true}, nil
	}
	if err := op.prepare(ctx); err != nil {
		return nil, err
	}

	cancelledCount := int32(0)
	err := parallel.WorkPool(min(len(op.rcls), 8), func(work chan<- func() error) {
		for _, rcl := range op.rcls {
			rcl := rcl
			work <- func() error {
				switch err := op.doCL(ctx, rcl); {
				case errors.Unwrap(err) == errCancelHonored:
					atomic.AddInt32(&cancelledCount, 1)
					return nil
				case err != nil:
					return errors.Annotate(err, "failed to post start message on CL %d %q", rcl.ID, rcl.ExternalID).Err()
				default:
					return nil
				}
			}
		}
	})
	switch {
	case err != nil:
		return nil, common.MostSevereError(err)
	case cancelledCount > 0:
		return &eventpb.LongOpCompleted{Cancelled: true}, nil
	default:
		return &eventpb.LongOpCompleted{}, nil
	}
}

func (op *PostStartMessageOp) prepare(ctx context.Context) error {
	eg, eCtx := errgroup.WithContext(ctx)
	eg.Go(func() (err error) {
		op.rcls, err = run.LoadRunCLs(eCtx, op.Run.ID, op.Run.CLs)
		return
	})
	eg.Go(func() (err error) {
		op.cfg, err = prjcfg.GetConfigGroup(eCtx, op.Run.ID.LUCIProject(), op.Run.ConfigGroupID)
		return
	})
	if err := eg.Wait(); err != nil {
		return err
	}

	op.botdataCLs = make([]botdata.ChangeID, len(op.rcls))
	for i, rcl := range op.rcls {
		op.botdataCLs[i].Host = rcl.Detail.GetGerrit().GetHost()
		op.botdataCLs[i].Number = rcl.Detail.GetGerrit().GetInfo().GetNumber()
	}
	return nil
}

func (op *PostStartMessageOp) doCL(ctx context.Context, rcl *run.RunCL) error {
	if rcl.Detail.GetGerrit() == nil {
		panic(fmt.Errorf("CL %d is not a Gerrit CL", rcl.ID))
	}

	if op.IsCancelRequested() {
		return errCancelHonored
	}
	switch posted, err := op.isAlreadyPosted(ctx, rcl); {
	case err != nil:
		return err
	case posted:
		logging.Debugf(ctx, "CL %d %s already has the starting message", rcl.ID, rcl.ExternalID)
		return nil
	}

	if op.IsCancelRequested() {
		return errCancelHonored
	}
	return op.post(ctx, rcl)
}

func (op *PostStartMessageOp) isAlreadyPosted(ctx context.Context, rcl *run.RunCL) (bool, error) {
	// Check if Gerrit CL already has the starting message by first checking CV's
	// own cache (CL entity in Datastore) and if the cache is old, fetching latest
	// info from Gerrit.
	cl := changelist.CL{ID: rcl.ID}
	switch err := datastore.Get(ctx, &cl); {
	case err == datastore.ErrNoSuchEntity:
		return false, errors.Annotate(err, "CL %d %s no longer exists", rcl.ID, rcl.ExternalID).Err()
	case err != nil:
		return false, errors.Annotate(err, "failed to load CL %d %s", rcl.ID, rcl.ExternalID).Tag(transient.Tag).Err()
	case op.isAlreadyPostedOn(rcl, cl.Snapshot.GetGerrit().GetInfo()):
		return true, nil
	case clock.Since(ctx, cl.Snapshot.GetExternalUpdateTime().AsTime()) < staleCLAgeThreshold:
		// Accept possibility of duplicate messages within the staleCLAgeThreshold.
		return false, nil
	}

	// Fetch the latest CL details from Gerrit.
	gc, err := op.GFactory.MakeClient(ctx, rcl.Detail.GetGerrit().GetHost(), op.Run.ID.LUCIProject())
	if err != nil {
		return false, err
	}
	ci, err := gc.GetChange(ctx, &gerritpb.GetChangeRequest{
		Project: rcl.Detail.GetGerrit().GetInfo().GetProject(),
		Number:  rcl.Detail.GetGerrit().GetInfo().GetNumber(),
		Options: []gerritpb.QueryOption{gerritpb.QueryOption_MESSAGES},
	})
	switch code := grpcutil.Code(err); code {
	case codes.OK:
		return op.isAlreadyPostedOn(rcl, ci), nil
	case codes.PermissionDenied, codes.NotFound:
		// This is permanent error which shouldn't be retried.
		return false, errors.Annotate(err, "no Gerrit.GetChange access to CL %d %s", rcl.ID, rcl.ExternalID).Err()
	default:
		return false, gerrit.UnhandledError(ctx, err, "failed to Gerrtit.GetChange on CL %d %s messages", rcl.ID, rcl.ExternalID)
	}
}

func (op *PostStartMessageOp) isAlreadyPostedOn(rcl *run.RunCL, ci *gerritpb.ChangeInfo) bool {
	// Look at latest messages first for efficiency,
	// and skip all messages which are too old.
	clTriggeredAt := rcl.Trigger.Time.AsTime()
	cutoff := clTriggeredAt.Add(-time.Hour)
	for i := len(ci.GetMessages()) - 1; i >= 0; i-- {
		m := ci.GetMessages()[i]
		if m.GetDate().AsTime().Before(cutoff) {
			// i-th message is too old, no need to check even older ones.
			return false
		}
		switch data, ok := botdata.Parse(m); {
		case !ok:
		case data.Action != botdata.Start:
		case data.TriggeredAt != clTriggeredAt:
		case data.Revision != rcl.Detail.GetGerrit().GetInfo().GetCurrentRevision():
		case len(data.CLs) != len(op.Run.CLs):
		default:
			return true
		}
	}
	return false
}

func (op *PostStartMessageOp) post(ctx context.Context, rcl *run.RunCL) error {
	msg, err := op.makeMessage(rcl)
	if err != nil {
		return errors.Annotate(err, "failed to generate the starting message").Err()
	}
	req := &gerritpb.SetReviewRequest{
		Project:    rcl.Detail.GetGerrit().GetInfo().GetProject(),
		Number:     rcl.Detail.GetGerrit().GetInfo().GetNumber(),
		RevisionId: rcl.Detail.GetGerrit().GetInfo().GetCurrentRevision(),
		// Kept compatible with CQDaemon to avoid breaking user filters.
		Tag:     "autogenerated:cq",
		Notify:  gerritpb.Notify_NOTIFY_NONE,
		Message: msg,
	}

	gc, err := op.GFactory.MakeClient(ctx, rcl.Detail.GetGerrit().GetHost(), op.Run.ID.LUCIProject())
	if err != nil {
		return err
	}
	_, err = gc.SetReview(ctx, req)
	switch code := grpcutil.Code(err); code {
	case codes.OK:
		return nil
	case codes.PermissionDenied, codes.NotFound:
		// This is permanent error which shouldn't be retried.
		return errors.Annotate(err, "no Gerrit.SetReview access to CL %d %s", rcl.ID, rcl.ExternalID).Err()
	default:
		return gerrit.UnhandledError(ctx, err, "failed to Gerrit.SetReview details of CL %d %s messages", rcl.ID, rcl.ExternalID)
	}
}

func (op *PostStartMessageOp) makeMessage(rcl *run.RunCL) (string, error) {
	humanMsg := usertext.OnRunStartedGerritMessage(op.Run, op.cfg, op.Env)
	bd := botdata.BotData{
		Action:      botdata.Start,
		CLs:         op.botdataCLs,
		Revision:    rcl.Detail.GetGerrit().GetInfo().GetCurrentRevision(),
		TriggeredAt: rcl.Trigger.Time.AsTime(),
	}
	return botdata.Append(humanMsg, bd)
}
