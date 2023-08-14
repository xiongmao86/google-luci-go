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

package tasks

import (
	"context"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/buildbucket/appengine/internal/metrics"
	"go.chromium.org/luci/buildbucket/appengine/model"
	pb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/buildbucket/protoutil"
)

type buildEntities struct {
	build *model.Build
	infra *model.BuildInfra
}

// getBuildsToSync gets the builds with the provided build ids and returns the
// builds (and their infra) that still don't have any update within
// updateTimeCutoff.
//
// It also validates the builds to confirm they all use the same backend and
// belong to the same LUCI project.
func getBuildsToSync(ctx context.Context, bIDs []int64, updateTimeCutoff time.Time) ([]*buildEntities, error) {
	var blds []*model.Build
	var infs []*model.BuildInfra
	var toGet []any
	for _, id := range bIDs {
		b := &model.Build{ID: id}
		inf := &model.BuildInfra{Build: datastore.KeyForObj(ctx, b)}
		blds = append(blds, b)
		infs = append(infs, inf)
		toGet = append(toGet, b, inf)
	}
	if err := datastore.Get(ctx, toGet...); err != nil {
		return nil, errors.Annotate(err, "error fetching builds ID %q", bIDs).Err()
	}

	var entitiesToSync []*buildEntities
	var luciProj, backend string
	for i, bld := range blds {
		inf := infs[i]
		switch {
		case protoutil.IsEnded(bld.Status):
			continue
		case inf.Proto.GetBackend().GetTask().GetId().GetId() == "":
			// No task is associated to the build yet, skip.
			continue
		case bld.Proto.UpdateTime.AsTime().After(updateTimeCutoff):
			// Build has been updated, skip.
			continue
		}

		if luciProj == "" {
			luciProj = bld.Proto.Builder.Project
		}
		if luciProj != bld.Proto.Builder.Project {
			return nil, errors.Reason("builds in a SyncBuildsWithBackendTasks should have the same LUCI project").Err()
		}

		if inf == nil || inf.Proto.GetBackend().GetTask().GetId().GetTarget() == "" {
			return nil, errors.Reason("backend target for build %d is not found", bld.ID).Err()
		}

		if backend == "" {
			backend = inf.Proto.Backend.Task.Id.Target
		}
		if backend != inf.Proto.Backend.Task.Id.Target {
			return nil, errors.Reason("builds in a SyncBuildsWithBackendTasks should have the same backend target").Err()
		}

		entitiesToSync = append(entitiesToSync, &buildEntities{build: bld, infra: inf})
	}
	return entitiesToSync, nil
}

// SyncBuildsWithBackendTasks fetches backend tasks for the builds of a project,
// then updates the builds.
//
// The task only retries if there's top level errors. In the case that a single
// build is failed to update, we'll wait for the next task to update it again.
func SyncBuildsWithBackendTasks(ctx context.Context, bIDs []int64, updateTimeCutoff *timestamppb.Timestamp) error {
	if len(bIDs) == 0 {
		return nil
	}

	entities, err := getBuildsToSync(ctx, bIDs, updateTimeCutoff.AsTime())
	if err != nil {
		return err
	}
	if len(entities) == 0 {
		// Nothing to sync.
		return nil
	}

	// Fetch backend tasks.
	// It has been confirmed that all builds are in the same LUCI project and use
	// the same backend.
	bc, err := NewBackendClient(ctx, entities[0].build.Proto.Builder.Project, entities[0].infra.Proto.Backend.Task.Id.Target)
	if err != nil {
		return tq.Fatal.Apply(errors.Annotate(err, "failed to connect to backend service").Err())
	}
	var taskIDs []*pb.TaskID
	for _, ent := range entities {
		taskIDs = append(taskIDs, ent.infra.Proto.Backend.Task.Id)
	}
	resp, err := bc.FetchTasks(ctx, &pb.FetchTasksRequest{TaskIds: taskIDs})
	if err != nil {
		return err
	}

	// Validate fetched tasks.
	taskMap := make(map[string]*pb.Task, len(resp.Tasks))
	for _, t := range resp.Tasks {
		if err := validateTask(t); err != nil {
			logging.Errorf(ctx, "invalid task in FetchTasks response: %s", err)
		}
		taskMap[t.Id.GetId()] = t
	}

	// Update entities for the builds that need to sync.
	var bIDsToSync []int64
	for _, ent := range entities {
		bIDsToSync = append(bIDsToSync, ent.build.ID)
	}

	var endedBld []*model.Build
	txErr := datastore.RunInTransaction(ctx, func(ctx context.Context) error {
		entities, err = getBuildsToSync(ctx, bIDsToSync, updateTimeCutoff.AsTime())
		switch {
		case err != nil:
			return err
		case len(entities) == 0:
			// Nothing to sync.
			return nil
		}
		logging.Infof(ctx, "updating %d builds with their backend tasks", len(entities))

		var toPut []any
		for _, ent := range entities {
			bld := ent.build
			inf := ent.infra
			taskID := inf.Proto.Backend.GetTask().GetId().GetId()
			if taskID == "" {
				// impossible.
				logging.Errorf(ctx, "failed to get backend task id for build %d", bld.ID)
				continue
			}
			fetchedTask := taskMap[taskID]
			if fetchedTask == nil {
				logging.Errorf(ctx, "failed to fetch backend task %s:%s", inf.Proto.Backend.GetTask().GetId().GetTarget(), taskID)
				continue
			}
			toSave, err := prepareUpdate(ctx, bld, inf, fetchedTask)
			if err != nil {
				logging.Errorf(ctx, "failed to update task for build %d: %s", bld.ID, err)
				continue
			}
			toPut = append(toPut, toSave...)

			if protoutil.IsEnded(fetchedTask.Status) {
				endedBld = append(endedBld, bld)
			}
		}
		return datastore.Put(ctx, toPut)
	}, nil)
	if txErr != nil {
		return transient.Tag.Apply(errors.Annotate(err, "failed to sync backend tasks").Err())
	}

	if len(endedBld) > 0 {
		for _, b := range endedBld {
			metrics.BuildCompleted(ctx, b)
		}
	}

	return nil
}
