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

package longops

import (
	"context"
	"fmt"
	"time"

	"go.chromium.org/luci/common/errors"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
	"go.chromium.org/luci/common/sync/parallel"
	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/gerrit"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/eventpb"
	"go.chromium.org/luci/cv/internal/run/impl/util"
)

// ExecutePostActionOp executes a PostAction.
type ExecutePostActionOp struct {
	*Base
	GFactory       gerrit.Factory
	postActionName string // for logging
}

// Do implements Operation interface.
func (op *ExecutePostActionOp) Do(ctx context.Context) (*eventpb.LongOpCompleted, error) {
	if op.IsCancelRequested() {
		return &eventpb.LongOpCompleted{Status: eventpb.LongOpCompleted_CANCELLED}, nil
	}
	rcls, err := run.LoadRunCLs(ctx, op.Run.ID, op.Run.CLs)
	if err != nil {
		return nil, err
	}
	postAct := op.Op.GetExecutePostAction().GetAction()
	op.postActionName = fmt.Sprintf("post-action-%s", postAct.GetName())

	// executor
	var executor func(context.Context, *run.RunCL) error
	switch w := postAct.GetAction().(type) {
	case *cfgpb.ConfigGroup_PostAction_VoteGerritLabels_:
		votes := w.VoteGerritLabels.GetVotes()
		if len(votes) == 0 {
			// This should never happen. If so, it's either
			// - the config validation has a bug,
			// - the stored config got messed up, or
			// - something went wrong badly.
			return nil, errors.Reason("voteGerritLabels: received no votes").Err()
		}
		labelsToSet := make(map[string]int32, len(votes))
		for _, vote := range votes {
			labelsToSet[vote.GetName()] = vote.GetValue()
		}
		executor = func(ctx context.Context, rcl *run.RunCL) error {
			return op.voteGerritLabels(ctx, rcl, labelsToSet)
		}
	default:
		panic(errors.Reason("unknown ExecutePostAction type %q", w).Err())
	}

	// fanout
	errs := make(errors.MultiError, len(rcls))
	perr := parallel.WorkPool(min(len(rcls), 8), func(work chan<- func() error) {
		for i, rcl := range rcls {
			i, rcl := i, rcl
			work <- func() error {
				errs[i] = executor(ctx, rcl)
				return nil
			}
		}
	})
	if perr != nil {
		panic(errors.Annotate(perr, "parallel.WorkPool").Err())
	}
	if err := errs.First(); err != nil {
		// TODO(ddoman): handle errors
		return nil, err
	}
	return &eventpb.LongOpCompleted{Status: eventpb.LongOpCompleted_SUCCEEDED}, nil
}

func (op *ExecutePostActionOp) voteGerritLabels(ctx context.Context, rcl *run.RunCL, labels map[string]int32) error {
	req := &gerritpb.SetReviewRequest{
		Project:    rcl.Detail.GetGerrit().GetInfo().GetProject(),
		Number:     rcl.Detail.GetGerrit().GetInfo().GetNumber(),
		RevisionId: rcl.Detail.GetGerrit().GetInfo().GetCurrentRevision(),
		Tag:        op.Run.Mode.GerritMessageTag(),
		Notify:     gerritpb.Notify_NOTIFY_NONE,
		Labels:     labels,
	}
	return util.MutateGerritCL(ctx, op.GFactory, rcl, req, 2*time.Minute, op.postActionName)
}
