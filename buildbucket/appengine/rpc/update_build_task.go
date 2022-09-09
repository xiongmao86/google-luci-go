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

package rpc

import (
	"context"

	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/grpc/appstatus"

	"go.chromium.org/luci/buildbucket/appengine/model"
	pb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/buildbucket/protoutil"
)

func validateTaskIdInBuild(ctx context.Context, req *pb.UpdateBuildTaskRequest, build *model.Build) (*model.Build, error) {
	if protoutil.IsEnded(req.GetTask().GetStatus()) {
		return nil, appstatus.Errorf(codes.FailedPrecondition, "cannot update an ended task")
	}
	if build.Proto.Infra.GetBackend() == nil {
		build.Proto.Infra.Backend = &pb.BuildInfra_Backend{Task: req.Task}
		return build, nil
	}
	if build.Proto.Infra.Backend.GetTask() == nil {
		build.Proto.Infra.Backend.Task = req.Task
		return build, nil
	}
	if build.Proto.Infra.Backend.Task.Id.GetId() != req.Task.Id.GetId() ||
		build.Proto.Infra.Backend.Task.Id.GetTarget() != req.Task.Id.GetTarget() {
		return nil, errors.Reason("task id in reuqest does not match task id associated with build").Err()
	}
	return build, nil
}

func (*Builds) UpdateBuildTask(ctx context.Context, req *pb.UpdateBuildTaskRequest) (*pb.Task, error) {
	_, bld, err := validateBuildTaskToken(ctx, req.GetBuildId())
	if err != nil {
		return nil, appstatus.BadRequest(errors.Annotate(err, "invalid build").Err())
	}

	// pre-check if the task can be updated before updating it with a transaction.
	// ensures that the taskID provided in the request matches the taskID that is
	// stored in the build model. If there is no task associated with the build model,
	// the task is associated here in build.Proto.Infra.Backend.Task
	build, err := validateTaskIdInBuild(ctx, req, bld)
	if err != nil {
		return nil, errors.Annotate(err, "invalid task").Err()
	}

	return build.Proto.Infra.Backend.Task, nil
}
