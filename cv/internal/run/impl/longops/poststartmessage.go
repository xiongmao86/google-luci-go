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
	"sync"
	"time"

	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
	"go.chromium.org/luci/common/retry"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/common/sync/parallel"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/common/lease"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/gerrit"
	"go.chromium.org/luci/cv/internal/gerrit/botdata"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/eventpb"
	"go.chromium.org/luci/cv/internal/run/impl/util"
	"go.chromium.org/luci/cv/internal/usertext"
)

// notPosted means start message wasn't posted yet.
//
// exists for readability only.
var notPosted time.Time

// defaultPostDurationLimit is the default max duration that PostStartMessageOp
// can spend for posting the start message.
//
// This is used only if the op is not set with a deadline.
const defaultPostDurationLimit = 8 * time.Minute

// PostStartMessageOp posts a start message on each of the Run CLs.
//
// PostStartMessageOp is a single-use object.
type PostStartMessageOp struct {
	// All public fields must be set.

	*Base
	GFactory gerrit.Factory
	Env      *common.Env

	// These private fields are set internally as implementation details.

	rcls []*run.RunCL
	cfg  *prjcfg.ConfigGroup

	lock           sync.Mutex
	latestPostedAt time.Time
}

// Do actually posts the start messages.
func (op *PostStartMessageOp) Do(ctx context.Context) (*eventpb.LongOpCompleted, error) {
	op.assertCalledOnce()

	if op.IsCancelRequested() {
		return &eventpb.LongOpCompleted{Status: eventpb.LongOpCompleted_CANCELLED}, nil
	}

	if err := op.prepare(ctx); err != nil {
		return nil, err
	}

	var cancel context.CancelFunc
	if t := op.Op.Deadline; t == nil || t.AsTime().IsZero() {
		ctx, cancel = clock.WithTimeout(ctx, defaultPostDurationLimit)
		defer cancel()
	} else {
		now := clock.Now(ctx)
		deadline := t.AsTime().Add(-30 * time.Second)
		if deadline.After(now) {
			ctx, cancel = clock.WithDeadline(ctx, deadline)
			defer cancel()
		}
	}
	errs := make(errors.MultiError, len(op.rcls))
	poolError := parallel.WorkPool(min(len(op.rcls), 8), func(work chan<- func() error) {
		for i, rcl := range op.rcls {
			i, rcl := i, rcl
			work <- func() error {
				switch posted, err := op.doCL(ctx, rcl); {
				case err != nil:
					// all errors will be aggregated across all CLs below.
					errs[i] = err
				default:
					op.lock.Lock()
					if op.latestPostedAt.IsZero() || op.latestPostedAt.Before(posted) {
						op.latestPostedAt = posted
					}
					op.lock.Unlock()
				}
				return nil
			}
		}
	})
	if poolError != nil {
		panic(fmt.Errorf("unexpected WorkPool error %s", poolError))
	}

	var firstTE, firstPE error
	var hasCanceled bool
	for i, err := range errs {
		switch {
		case err == nil:
		case errors.Unwrap(err) == errCancelHonored:
			hasCanceled = true
		case transient.Tag.In(err):
			if firstTE == nil {
				firstTE = err
			}
		default:
			if firstPE == nil {
				firstPE = err
			}
			logging.Errorf(ctx, "failed to post start message on CL %d %q: %s",
				op.rcls[i].ID, op.rcls[i].ExternalID, err)
		}
	}
	result := &eventpb.LongOpCompleted{
		Result: &eventpb.LongOpCompleted_PostStartMessage_{
			PostStartMessage: &eventpb.LongOpCompleted_PostStartMessage{},
		},
	}
	switch {
	case firstPE != nil, firstTE != nil:
		result.Status = eventpb.LongOpCompleted_FAILED
	case hasCanceled:
		result.Status = eventpb.LongOpCompleted_CANCELLED
	default:
		result.Status = eventpb.LongOpCompleted_SUCCEEDED
		result.GetPostStartMessage().Time = timestamppb.New(op.latestPostedAt)
	}
	// doCL() retries the gerrit request as many times as possible until
	// 30 secs before the op deadline. In any cases, there is no reason to
	// return an error to trigger a retry on the TQ task.
	return result, nil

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

	return nil
}

func (op *PostStartMessageOp) doCL(ctx context.Context, rcl *run.RunCL) (time.Time, error) {
	if rcl.Detail.GetGerrit() == nil {
		panic(fmt.Errorf("CL %d is not a Gerrit CL", rcl.ID))
	}
	req, err := op.makeSetReviewReq(rcl)
	if err != nil {
		return notPosted, err
	}
	var lastNonDeadlineErr error
	var postedAt time.Time
	queryOpts := []gerritpb.QueryOption{gerritpb.QueryOption_MESSAGES}
	err = retry.Retry(ctx, op.makeRetryFactory(), func() (perr error) {
		if op.IsCancelRequested() {
			return errCancelHonored
		}
		switch postedAt, perr = util.IsActionTakenOnGerritCL(ctx, op.GFactory, rcl, queryOpts, op.hasStartMessagePosted); {
		case postedAt != notPosted:
			logging.Debugf(ctx, "CL %d %s already has the starting message at %s", rcl.ID, rcl.ExternalID, postedAt)
			return nil
		case perr == nil:
		case errors.Unwrap(perr) != context.DeadlineExceeded:
			lastNonDeadlineErr = perr
			fallthrough
		default:
			return errors.Annotate(perr, "failed to check if message was already posted").Err()
		}

		switch perr = util.MutateGerritCL(ctx, op.GFactory, rcl, req, 2*time.Minute, "post-start-message"); {
		case perr == nil:
			// NOTE: to avoid another round-trip to Gerrit, use the CV time here even
			// though it isn't the same as what Gerrit recorded.
			postedAt = clock.Now(ctx).Truncate(time.Second)
		case errors.Unwrap(perr) != context.DeadlineExceeded:
			lastNonDeadlineErr = perr
			fallthrough
		default:
			logging.Debugf(ctx, "PostStartMessageOp: failed to mutate Gerrit CL: %s", perr)
		}
		return perr
	}, nil)

	switch {
	case err == nil:
		return postedAt, nil
	case errors.Unwrap(err) == context.DeadlineExceeded && lastNonDeadlineErr != nil:
		// if the deadline error occurred after retries, then returns the last
		// error before the deadline error. It should be more informative than
		// `context deadline exceeded`.
		return notPosted, lastNonDeadlineErr
	default:
		return notPosted, err
	}
}

// hasStartMessagePosted returns when the start message was posted on a CL or
// zero time.
func (op *PostStartMessageOp) hasStartMessagePosted(rcl *run.RunCL, ci *gerritpb.ChangeInfo) time.Time {
	// Look at latest messages first for efficiency,
	// and skip all messages which are too old.
	clTriggeredAt := rcl.Trigger.Time.AsTime()
	for i := len(ci.GetMessages()) - 1; i >= 0; i-- {
		m := ci.GetMessages()[i]
		t := m.GetDate().AsTime()
		if t.Before(clTriggeredAt) {
			// i-th message is too old, no need to check even older ones.
			return notPosted
		}
		switch data, ok := botdata.Parse(m); {
		case !ok:
		case data.Action != botdata.Start:
		case data.TriggeredAt != clTriggeredAt:
		case data.Revision != rcl.Detail.GetGerrit().GetInfo().GetCurrentRevision():
		default:
			return t
		}
	}
	return notPosted
}

func (op *PostStartMessageOp) makeSetReviewReq(rcl *run.RunCL) (*gerritpb.SetReviewRequest, error) {
	humanMsg := usertext.OnRunStartedGerritMessage(op.Run, op.cfg, op.Env)
	bd := botdata.BotData{
		Action:      botdata.Start,
		Revision:    rcl.Detail.GetGerrit().GetInfo().GetCurrentRevision(),
		TriggeredAt: rcl.Trigger.Time.AsTime(),
	}
	msg, err := botdata.Append(humanMsg, bd)
	if err != nil {
		return nil, errors.Annotate(err, "failed to generate the starting message").Err()
	}
	return &gerritpb.SetReviewRequest{
		Project:    rcl.Detail.GetGerrit().GetInfo().GetProject(),
		Number:     rcl.Detail.GetGerrit().GetInfo().GetNumber(),
		RevisionId: rcl.Detail.GetGerrit().GetInfo().GetCurrentRevision(),
		Tag:        op.Run.Mode.GerritMessageTag(),
		Notify:     gerritpb.Notify_NOTIFY_NONE,
		Message:    msg,
	}, nil
}

func (op *PostStartMessageOp) makeRetryFactory() retry.Factory {
	return lease.RetryIfLeased(transient.Only(func() retry.Iterator {
		return &retry.ExponentialBackoff{
			Limited: retry.Limited{
				Delay:   100 * time.Millisecond,
				Retries: -1, // unlimited
			},
			Multiplier: 2,
			MaxDelay:   1 * time.Minute,
		}
	}))
}
