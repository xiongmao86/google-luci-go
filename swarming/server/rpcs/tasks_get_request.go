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

package rpcs

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/server/auth"
	apipb "go.chromium.org/luci/swarming/proto/api_v2"
	"go.chromium.org/luci/swarming/server/acls"
	"go.chromium.org/luci/swarming/server/model"
)

// taskRequestToResponse converts a model.TaskRequest to apipb.TaskRequestResponse.
func taskRequestToResponse(ctx context.Context, req *apipb.TaskIdRequest, taskRequest *model.TaskRequest) (*apipb.TaskRequestResponse, error) {
	properties, err := taskRequest.TaskSlices[0].Properties.ToProto(ctx, taskRequest.Key)
	if err != nil {
		return nil, errors.Annotate(err, "TaskProperties ToProto").Err()
	}
	// Create the list of task slices
	taskSlices := []*apipb.TaskSlice{}
	for _, slice := range taskRequest.TaskSlices {
		s, err := slice.ToProto(ctx, taskRequest.Key)
		if err != nil {
			return nil, errors.Annotate(err, "TaskSlice ToProto").Err()
		}
		taskSlices = append(taskSlices, s)
	}
	return &apipb.TaskRequestResponse{
		TaskId:               req.TaskId,
		ExpirationSecs:       int32(taskRequest.Expiration.Second()),
		Name:                 taskRequest.Name,
		ParentTaskId:         taskRequest.ParentTaskID.Get(),
		Priority:             int32(taskRequest.Priority),
		Properties:           properties,
		Tags:                 taskRequest.Tags,
		CreatedTs:            timestamppb.New(taskRequest.Created),
		User:                 taskRequest.User,
		Authenticated:        taskRequest.Authenticated.Value(),
		TaskSlices:           taskSlices,
		ServiceAccount:       taskRequest.ServiceAccount,
		Realm:                taskRequest.Realm,
		PubsubTopic:          taskRequest.PubSubTopic,
		PubsubUserdata:       taskRequest.PubSubUserData,
		BotPingToleranceSecs: int32(taskRequest.BotPingToleranceSecs),
		RbeInstance:          taskRequest.RBEInstance,
		Resultdb:             taskRequest.ResultDB.ToProto(),
	}, nil
}

// GetRequest fetches a model.TaskRequest for a given apipb.TaskIdRequest.
func (*TasksServer) GetRequest(ctx context.Context, req *apipb.TaskIdRequest) (*apipb.TaskRequestResponse, error) {
	if req.TaskId == "" {
		return nil, appstatus.BadRequest(errors.New("task_id was nil"))
	}
	taskReqKey, err := model.UnpackTaskRequestKey(ctx, req.TaskId)
	if err != nil {
		return nil, appstatus.Errorf(codes.Internal, "Error getting TaskRequestKey for task_id %s: %s", req.TaskId, err)
	}
	taskRequest := &model.TaskRequest{Key: taskReqKey}
	err = datastore.Get(ctx, taskRequest)
	switch {
	case err == datastore.ErrNoSuchEntity:
		return nil, appstatus.Errorf(codes.NotFound, "No entity found for task_id %s: %s", req.TaskId, err)
	case err != nil:
		return nil, appstatus.Errorf(codes.Internal, "Datastore error fetching TaskRequest for task_id %s: %s", req.TaskId, err)
	}
	user := auth.CurrentIdentity(ctx)
	pool := taskRequest.GetPool()
	err = State(ctx).ACL.CheckPoolPerm(ctx, pool, acls.PermTasksGet)
	if err != nil {
		return nil, appstatus.Errorf(codes.PermissionDenied, "User %s does not have permission to get TaskRequest for task_id %s: %s", user.Value(), req.TaskId, err)
	}
	return taskRequestToResponse(ctx, req, taskRequest)
}
