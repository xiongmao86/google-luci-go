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

package tasks

import (
	"context"

	"github.com/google/uuid"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/buildbucket/appengine/model"
	taskdefs "go.chromium.org/luci/buildbucket/appengine/tasks/defs"
	pb "go.chromium.org/luci/buildbucket/proto"
)

func PushPendingBuildTask(ctx context.Context, bID int64, fullname *pb.BuilderID) error {
	bldrQID := builderQueueID(ctx, fullname)
	bldrQ := &model.BuilderQueue{ID: bldrQID}
	bldr := &model.Builder{
		ID:     fullname.Builder,
		Parent: model.BucketKey(ctx, fullname.Project, fullname.Bucket),
	}
	err := datastore.RunInTransaction(ctx, func(ctx context.Context) error {
		if err := datastore.Get(ctx, bldrQ, bldr); err != nil {
			switch merr, ok := err.(errors.MultiError); {
			case ok && merr[1] != nil:
				// Error getting the builder is not recoverable.
				return merr[1]
			case ok && errors.Contains(merr[0], datastore.ErrNoSuchEntity):
				// BuilderQueue does not exist for this builder, yet.
				// The BuilderQueue entity will be created at the end of the flow.
			default:
				return err
			}
		}

		mcb := bldr.Config.GetMaxConcurrentBuilds()
		// Check if there are pending builds.
		// If not, and we haven't reached the maximum concurrent builds (mcb),
		// trigger a new build. Otherwise, add it to the pending queue.
		if len(bldrQ.PendingBuilds) == 0 && len(bldrQ.TriggeredBuilds) < int(mcb) {
			if err := CreateBackendBuildTask(ctx, &taskdefs.CreateBackendBuildTask{
				BuildId:   bID,
				RequestId: uuid.New().String(),
			}); err != nil {
				return err
			}
			bldrQ.TriggeredBuilds = append(bldrQ.TriggeredBuilds, bID)
		} else {
			bldrQ.PendingBuilds = append(bldrQ.PendingBuilds, bID)
			// If there are pending builds but we haven't reached the maximum concurrent builds,
			// trigger pending builds to reach max concurrent builds.
			if len(bldrQ.TriggeredBuilds) < int(mcb) {
				// TODO: Run CreatePopPendingBuildTask() with a nil build_id.
				return errors.Reason("not implemented").Err()
			}
		}
		if err := datastore.Put(ctx, bldrQ); err != nil {
			return errors.Annotate(err, "failed to update the BuilderQueue: %s", bldrQID).Err()
		}
		return nil
	}, nil)
	if err != nil {
		return errors.Annotate(err, "error updating BuilderQueue for builder %s and build %d", bldrQID, bID).Err()
	}
	return nil
}

// builderQueueID returns the full name of the builder in the format "<project>:<bucket>:<builder>".
func builderQueueID(ctx context.Context, brID *pb.BuilderID) string {
	return brID.Project + ":" + brID.Bucket + ":" + brID.Builder
}
