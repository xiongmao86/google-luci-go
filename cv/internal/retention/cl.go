// Copyright 2024 The LUCI Authors.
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

package retention

import (
	"context"
	"strconv"
	"time"

	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/common/sync/parallel"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/run/runquery"
)

// scheduleWipeoutCLTasks schedules tasks to wipe out old CLs that are out of
// the retention period.
//
// The tasks will be uniformly distributed over the next 16 hours.
// TODO(yiwzhang): change it to 1 hour after the first execution.
func scheduleWipeoutCLTasks(ctx context.Context, tqd *tq.Dispatcher) error {
	cls, err := changelist.QueryCLIDsUpdatedBefore(ctx, clock.Now(ctx).Add(-retentionPeriod))
	switch {
	case err != nil:
		return err
	case len(cls) == 0:
		return nil
	}
	logging.Infof(ctx, "scheduling wipeoutCL task for %d CL", len(cls))
	return parallel.WorkPool(min(10, len(cls)), func(workCh chan<- func() error) {
		for _, clid := range cls {
			clid := clid
			workCh <- func() error {
				clidStr := strconv.FormatInt(int64(clid), 10)
				return tqd.AddTask(ctx, &tq.Task{
					Title: clidStr,
					Payload: &WipeoutCLTask{
						Id: int64(clid),
					},
					Delay: common.DistributeOffset(16*time.Hour, clidStr),
				})
			}
		}
	})
}

func registerWipeoutCLTask(tqd *tq.Dispatcher) {
	tqd.RegisterTaskClass(tq.TaskClass{
		ID:           "wipeout-cl",
		Queue:        "data-retention",
		Prototype:    &WipeoutCLTask{},
		Kind:         tq.NonTransactional,
		Quiet:        true,
		QuietOnError: true,
		Handler: func(ctx context.Context, payload proto.Message) error {
			task := payload.(*WipeoutCLTask)
			err := wipeoutCL(ctx, common.CLID(task.GetId()))
			return common.TQifyError(ctx, err)
		},
	})
}

// wipeoutCL wipes out the given CL if CL is no longer in retention period and
// is no longer referenced by any runs.
//
// No-op if the CL doesn't exists. It might get deleted already.
func wipeoutCL(ctx context.Context, clid common.CLID) error {
	ctx = logging.SetField(ctx, "CL", clid)

	cl := &changelist.CL{ID: clid}
	switch err := datastore.Get(ctx, cl); {
	case errors.Is(err, datastore.ErrNoSuchEntity):
		logging.Warningf(ctx, "CL does not exist")
		return nil
	case err != nil:
		return errors.Annotate(err, "failed to load CL").Tag(transient.Tag).Err()
	case !cl.UpdateTime.Before(clock.Now(ctx).Add(-retentionPeriod)):
		// skip if it is still in the retention period.
		logging.Warningf(ctx, "WipeoutCL: too young to wipe out: %s < %s",
			clock.Now(ctx).Sub(cl.UpdateTime), retentionPeriod)
		return nil
	}

	runs, err := runquery.CLQueryBuilder{
		CLID:  clid,
		Limit: 1, // As long as there is 1 run referencing this CL, CV can't delete
	}.GetAllRunKeys(ctx)
	switch {
	case err != nil:
		return errors.Annotate(err, "failed to query runs involving CL %d", clid).Tag(transient.Tag).Err()
	case len(runs) > 0:
		logging.Warningf(ctx, "WipeoutCL: skip wipeout because CL is still referenced by run %s", runs[0].StringID())
		return nil
	}

	if err := cl.Delete(ctx); err != nil {
		return errors.Annotate(err, "failed to delete CL %d", clid).Tag(transient.Tag).Err()
	}
	return nil
}
