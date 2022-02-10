// Copyright 2022 The LUCI Authors.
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

package buildcron

import (
	"context"
	"time"

	"golang.org/x/sync/errgroup"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/buildbucket/appengine/internal/metrics"
	"go.chromium.org/luci/buildbucket/appengine/internal/notify"
	"go.chromium.org/luci/buildbucket/appengine/model"
	"go.chromium.org/luci/buildbucket/appengine/tasks"
	taskdefs "go.chromium.org/luci/buildbucket/appengine/tasks/defs"
	pb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/buildbucket/protoutil"
)

func expire(now time.Time, b *model.Build) {
	protoutil.SetStatus(now, b.Proto, pb.Status_INFRA_FAILURE)
	if b.Proto.StatusDetails == nil {
		b.Proto.StatusDetails = &pb.StatusDetails{}
	}
	b.Proto.StatusDetails.Timeout = &pb.StatusDetails_Timeout{}
	b.ClearLease()
}

func addTasks(ctx context.Context, b *model.Build) error {
	eg, ctx := errgroup.WithContext(ctx)
	eg.Go(func() error {
		return notify.NotifyPubSub(ctx, b)
	})
	eg.Go(func() error {
		return tasks.ExportBigQuery(ctx, &taskdefs.ExportBigQuery{BuildId: b.ID})
	})
	eg.Go(func() error {
		return tasks.FinalizeResultDB(ctx, &taskdefs.FinalizeResultDB{BuildId: b.ID})
	})
	return eg.Wait()
}

// TimeoutExpiredBuilds marks incomplete builds that were created longer than
// model.BuildMaxCompletionTime w/ INFRA_FAILURE.
func TimeoutExpiredBuilds(ctx context.Context) error {
	// Queries within a transcation must include an Ancestor filter.
	// Hence, this searches expired builds out of a transaction first, and then
	// update them in a transaction.
	var sch, st, expired []*model.Build
	eg, ectx := errgroup.WithContext(ctx)
	q := datastore.NewQuery(model.BuildKind).
		Gt("__key__", buildKeyByAge(ctx, model.BuildMaxCompletionTime)).
		Limit(256).
		KeysOnly(true)
	eg.Go(func() error {
		q := q.Eq("status_v2", pb.Status_SCHEDULED)
		return errors.Annotate(
			datastore.GetAll(ectx, q, &sch), "querying SCHEDULED builds").Err()
	})
	eg.Go(func() error {
		q := q.Eq("status_v2", pb.Status_STARTED)
		return errors.Annotate(
			datastore.GetAll(ectx, q, &st), "querying STARTED builds").Err()
	})
	if err := eg.Wait(); err != nil {
		return err
	}

	err := datastore.RunInTransaction(ctx, func(ctx context.Context) error {
		if err := datastore.Get(ctx, sch, st); err != nil {
			return err
		}
		now := clock.Now(ctx)
		expired = make([]*model.Build, 0, len(sch)+len(st))
		for _, b := range sch {
			// skip updating, if it's no longer with a non-terminal status.
			if b.Proto.Status != pb.Status_SCHEDULED && b.Proto.Status != pb.Status_STARTED {
				continue
			}
			expire(now, b)
			expired = append(expired, b)
			if err := addTasks(ctx, b); err != nil {
				return errors.Annotate(err, "adding TQ-tasks").Err()
			}
		}
		for _, b := range st {
			// skip if ...
			if b.Proto.Status != pb.Status_SCHEDULED && b.Proto.Status != pb.Status_STARTED {
				continue
			}
			expire(now, b)
			expired = append(expired, b)
			if err := addTasks(ctx, b); err != nil {
				return errors.Annotate(err, "adding TQ-tasks").Err()
			}
		}
		return errors.Annotate(datastore.Put(ctx, expired),
			"marking over-running builds w/ INFRA_FAILURE").Err()
	}, nil)

	if err == nil {
		for _, b := range expired {
			logging.Infof(ctx, "Build %d: completed by cron(expire_builds) with status %q",
				b.ID, b.Status)
			metrics.BuildCompleted(ctx, b)
		}
	}
	return err
}

// ResetExpiredLeases resets expired leases.
func ResetExpiredLeases(ctx context.Context) error {
	// TODO: implement me
	return nil
}
