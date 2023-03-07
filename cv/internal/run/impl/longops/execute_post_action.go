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

	"go.chromium.org/luci/common/errors"

	"go.chromium.org/luci/cv/internal/gerrit"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/eventpb"
	"go.chromium.org/luci/cv/internal/run/postaction"
)

// ExecutePostActionOp executes a PostAction.
type ExecutePostActionOp struct {
	*Base
	GFactory gerrit.Factory

	// testPreDo gets called before Do() is called.
	//
	// It's to be used in unit tests.
	testPreDo func()
}

// Do implements Operation interface.
func (op *ExecutePostActionOp) Do(ctx context.Context) (*eventpb.LongOpCompleted, error) {
	if op.IsCancelRequested() {
		return &eventpb.LongOpCompleted{Status: eventpb.LongOpCompleted_CANCELLED}, nil
	}
	rcls, err := run.LoadRunCLs(ctx, op.Run.ID, op.Run.CLs)
	if err != nil {
		return nil, errors.Annotate(err, "run.LoadRunCLs").Err()
	}

	exeCtx, exeStop := context.WithCancel(ctx)
	waitCtx, waitStop := context.WithCancel(ctx)
	defer waitStop()
	go func() {
		select {
		case <-waitCtx.Done():
		case <-op.WaitCancelRequest():
			exeStop()
		}
	}()

	exe := postaction.NewExecutor(op.GFactory, rcls, op.Op.GetExecutePostAction())
	var status eventpb.LongOpCompleted_Status
	if op.testPreDo != nil {
		op.testPreDo()
	}
	switch err = exe.Do(exeCtx); {
	case err == nil:
		status = eventpb.LongOpCompleted_SUCCEEDED
	case op.IsCancelRequested():
		status = eventpb.LongOpCompleted_CANCELLED
	case exeCtx.Err() != nil:
		status = eventpb.LongOpCompleted_EXPIRED
	default:
		status = eventpb.LongOpCompleted_FAILED
	}

	// TODO(ddoman): report the RunLogs from the executor
	return &eventpb.LongOpCompleted{
		Status: status,
		Result: &eventpb.LongOpCompleted_ExecutePostAction{},
	}, err
}
