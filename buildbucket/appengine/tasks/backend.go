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

package tasks

import (
	"context"

	"go.chromium.org/luci/common/errors"

	"go.chromium.org/luci/buildbucket/appengine/model"
	pb "go.chromium.org/luci/buildbucket/proto"
)

// SyncBuildWithBackend synchronizes the build with the Backend.
func SyncBuildWithBackend(ctx context.Context, buildID int64, generation int64) error {
	return errors.Reason("Method not implemented").Err()
}

// syncBuildWithBackendTaskResult syncs Build entity in the datastore with a result of the backend task.
func syncBuildWithBackendTaskResult(ctx context.Context, buildID int64, taskID string) error {
	return errors.Reason("Method not implemented").Err()
}

// updateBuildFromBackendTaskResult mutate the build and infra entities according to
// the given task result. Return true if the build status has been changed.
// Note, it will not write the entities into Datastore.
func updateBuildFromBackendTaskResult(ctx context.Context, bld *model.Build, infra *model.BuildInfra, task *pb.Task) (bool, error) {
	return false, errors.Reason("Method not implemented").Err()
}

// createBackendTask creates a backend task for the build.
func createBackendTask(ctx context.Context, build *model.Build) error {
	return errors.Reason("Method not implemented").Err()
}
