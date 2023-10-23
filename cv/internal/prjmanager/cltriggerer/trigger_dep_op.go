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

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/common/lease"
	"go.chromium.org/luci/cv/internal/gerrit"
	"go.chromium.org/luci/cv/internal/gerrit/trigger"
	"go.chromium.org/luci/cv/internal/prjmanager/prjpb"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/grpc/grpcutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
)

type triggerDepResult struct {
	voteDone bool
	postDone bool
	lastErr  error
}

type triggerDepOp struct {
	depCLID   int64
	originEID string
	trigger   *run.Trigger

	result     triggerDepResult
	isCanceled func() bool
}

func makeTriggerDepOps(originEID string, payload *prjpb.TriggeringCLDeps, isCanceled func() bool) []*triggerDepOp {
	deps := payload.GetDepClids()
	if len(deps) == 0 {
		return nil
	}
	ret := make([]*triggerDepOp, len(deps))
	for i, dep := range deps {
		ret[i] = &triggerDepOp{
			depCLID:    dep,
			originEID:  originEID,
			trigger:    payload.GetTrigger(),
			isCanceled: isCanceled,
		}
	}
	return ret
}

func (op *triggerDepOp) isSucceeded() bool {
	// This checks only vote op status only, not posting op status.
	//
	// If the request with comment failed, whereas the vote request succeeded,
	// either Gerrit or CV is in an unusual status. If this returned false
	// in case vote suceeded but comment posting failed, PM would falsely
	// believe the vote Operation failed and schedule PurgerCL task to purge
	// the CQ votes all the other CLs, including the originating CL.
	//
	// The posted comment doesn't intend to take anyone's attention, anyways,
	// and the CL author will receive notifications when the Run starts,
	// anyways.
	//
	// Hence, it's not a big deal to skip posting the vote-reason comment
	// in case the comment post call fails after a CQ vote success.
	return op != nil && op.result.voteDone
}

func (op *triggerDepOp) isPermanentlyFailed() bool {
	if op == nil {
		return false
	}
	switch err := errors.Unwrap(op.result.lastErr); err {
	case nil, context.Canceled, context.DeadlineExceeded:
		return false
	default:
		return !transient.Tag.In(err)
	}
}

// getCLError() returns changelist.CLError_TriggerDeps for the permanent error.
//
// Panic if the lastErr is not a permanent error.
func (op *triggerDepOp) getCLError() *changelist.CLError_TriggerDeps {
	if !op.isPermanentlyFailed() {
		panic(fmt.Errorf("FIXME: triggerDepOp.getCLError() called for non-permanent error"))
	}

	failure := &changelist.CLError_TriggerDeps{}
	switch grpcutil.Code(op.result.lastErr) {
	case codes.OK:
		panic(fmt.Errorf("FIXME: triggerDepOp.result.lastErr with codes.OK"))
	case codes.PermissionDenied:
		failure.PermissionDenied = append(failure.PermissionDenied,
			&changelist.CLError_TriggerDeps_PermissionDenied{
				Clid:  op.depCLID,
				Email: op.trigger.GetEmail(),
			},
		)
	case codes.NotFound:
		failure.NotFound = append(failure.NotFound, op.depCLID)
	default:
		failure.InternalGerritError = append(failure.InternalGerritError, op.depCLID)
	}
	return failure
}

func (op *triggerDepOp) shouldSkip(ctx context.Context, depCL *changelist.CL) bool {
	if op.isCanceled() {
		return true
	}

	// Skip voting if the CL already have a CQ vote.
	switch mode := findCQTriggerMode(depCL); mode {
	case "":
	case string(run.FullRun):
		logging.Infof(ctx, "the CL is voted already; skip triggering")
		return true
	default:
		logging.Infof(ctx, "the CL is voted for %q; overriding", mode)
	}
	return false
}

func (op *triggerDepOp) execute(ctx context.Context, gFactory gerrit.Factory, luciPrj string) error {
	// Lease the CL to prevent other unexpected CL updates, during the vote
	// process.
	ctx, leaseClose, lErr := lease.ApplyOnCL(ctx, common.CLID(op.depCLID), 2*time.Minute, "triggerDepOp")
	if lErr != nil {
		return lErr
	}
	defer leaseClose()
	depCL := &changelist.CL{ID: common.CLID(op.depCLID)}
	if err := changelist.LoadCLs(ctx, []*changelist.CL{depCL}); err != nil {
		return err
	}
	if op.shouldSkip(ctx, depCL) {
		op.result.voteDone = true
		op.result.postDone = true
		return nil
	}
	gc, err := gFactory.MakeClient(ctx, depCL.Snapshot.GetGerrit().GetHost(), luciPrj)
	if err != nil {
		return errors.Annotate(err, "gFactory.MakeClient").Err()
	}
	voteReason, req := op.makeSetReviewRequest(depCL)
	return gFactory.MakeMirrorIterator(ctx).RetryIfStale(func(opt grpc.CallOption) error {
		if op.isCanceled() {
			return nil
		}
		var err error
		// Two SetReview requests
		// - one for label vote on behalf of the original triggerer.
		// - one for posting a message to indicate the reason of the vote.
		if !op.result.voteDone {
			req.Message = ""
			req.OnBehalfOf = op.trigger.GetGerritAccountId()
			_, err = gc.SetReview(ctx, req, opt)
			op.result.lastErr = processGerritErr(ctx, err)
			if op.result.lastErr != nil {
				return op.result.lastErr
			}
			op.result.voteDone = true
		}
		if !op.result.postDone {
			req.Message = voteReason
			req.OnBehalfOf = 0
			_, err := gc.SetReview(ctx, req, opt)
			op.result.lastErr = processGerritErr(ctx, err)
			if op.result.lastErr != nil {
				return op.result.lastErr
			}
			op.result.voteDone = true
		}
		return nil
	})
}

func processGerritErr(ctx context.Context, err error) error {
	switch grpcutil.Code(err) {
	case codes.OK:
		return nil
	case codes.PermissionDenied:
		return err
	case codes.NotFound:
		// This is known to happen on new CLs or on recently created
		// revisions.
		return grpcutil.NotFoundTag.Apply(gerrit.ErrStaleData)
	default:
		return gerrit.UnhandledError(ctx, err, "Gerrit.SetReview")
	}
}

func (op *triggerDepOp) makeSetReviewRequest(depCL *changelist.CL) (string, *gerritpb.SetReviewRequest) {
	var msg string
	mode := op.trigger.GetMode()
	msg = fmt.Sprintf(
		"Triggering %s, because %s is triggered on %s, which depends on this CL",
		mode, mode, op.originEID)

	return msg, &gerritpb.SetReviewRequest{
		Project:    depCL.Snapshot.GetGerrit().GetInfo().GetProject(),
		Number:     depCL.Snapshot.GetGerrit().GetInfo().GetNumber(),
		RevisionId: "current",
		// The author will be notified by the run start message, anyways.
		Notify: gerritpb.Notify_NOTIFY_NONE,
		Labels: map[string]int32{
			trigger.CQLabelName: trigger.CQVoteByMode(run.Mode(op.trigger.GetMode())),
		},
	}
}

func findCQTriggerMode(cl *changelist.CL) string {
	trs := trigger.Find(&trigger.FindInput{
		ChangeInfo: cl.Snapshot.GetGerrit().GetInfo(),
	})
	if trs == nil {
		return ""
	}
	return trs.CqVoteTrigger.GetMode()
}
