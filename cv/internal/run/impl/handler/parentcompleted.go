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

package handler

import (
	"context"
	"time"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/impl/state"
)

const parentRunDidNotSucceedReason = "Parent run failed or was cancelled."

// OnParentCompletedEvents implements Handler interface.
func (impl *Impl) OnParentCompleted(ctx context.Context, rs *state.RunState) (*Result, error) {
	if run.IsEnded(rs.Status) {
		// another parent run might have failed and cancelled this child run already
		return &Result{State: rs}, nil
	}

	runs, errs := run.LoadRunsFromIDs(rs.DepRuns...).Do(ctx)
	for i, r := range runs {
		switch err := errs[i]; {
		case err == datastore.ErrNoSuchEntity:
			panic(err)
		case err != nil:
			return nil, errors.Annotate(err, "failed to load run %s", r.ID).Tag(transient.Tag).Err()
		default:
			switch r.Status {
			case run.Status_STATUS_UNSPECIFIED:
				err := errors.Reason("CRITICAL: can't start a Run %q, parent Run %s has unspecified status", rs.ID, r.ID).Err()
				common.LogError(ctx, err)
				panic(err)
			case !run.IsEnded(r.Status):
				// If not all rs.RunDeps have ended there's nothing to do.
				return &Result{State: rs}, nil
			case run.Status_FAILED, run.Status_CANCELLED:
				return impl.onParentRunUnsuccessful(ctx, rs, r)
			}
		}
	}
	// If we get this far, it means all parent runs have ended and have not failed or been cancelled.
	// We can submit this run.
	if rs.Status == run.Status_WAITING_FOR_SUBMISSION {
		return &Result{
			State: rs,
			SideEffectFn: func(ctx context.Context) error {
				if err := impl.RM.NotifyReadyForSubmission(ctx, rs.ID, time.Time{}); err != nil {
					return err
				}
				return nil
			},
		}, nil
	}
	// All parents have succeeded but rs is not ready to be submitted yet.
	return &Result{State: rs}, nil
}

func (impl *Impl) onParentRunUnsuccessful(ctx context.Context, rs *state.RunState) (*Result, error) {
	if rs.State == run.Status_SUBMITTING {
		panic("run should not have been submitted")
	}

	rs = rs.ShallowCopy()
	rims := make(map[common.CLID]reviewInputMeta, len(rs.CLs))
	whoms := rs.Mode.GerritNotifyTargets()
	for _, id := range rs.CLs {
		rims[id] = reviewInputMeta{
			notify: whoms,
			// Add the same set of group/people to the attention set.
			addToAttention: whoms,
			reason:         parentRunDidNotSucceedReason,
			message:        parentRunDidNotSucceedReason,
		}
	}
	scheduleTriggersReset(ctx, rs, rims, run.Status_CANCELLED)
	return &Result{
		State: rs,
	}, nil
}
