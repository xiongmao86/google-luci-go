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

package rpc

import (
	"context"
	"fmt"

	cloudbuild "cloud.google.com/go/cloudbuild/apiv1"
	"cloud.google.com/go/cloudbuild/apiv1/v2/cloudbuildpb"
	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/gae/service/info"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/server/auth"

	"go.chromium.org/luci/cloudbuild/common"
	"go.chromium.org/luci/cloudbuild/model"
	"go.chromium.org/luci/cloudbuild/steps"

	bbpb "go.chromium.org/luci/buildbucket/proto"
)

// validateAuth ensures that Buildbucket is the only user calling RunTask.
func validateAuth(ctx context.Context, realm string) error {
	user := auth.CurrentIdentity(ctx)
	// Only buildbucket should be calling this RPC.
	logging.Infof(ctx, "user is: %v", user)
	if user.Value() == "infra-scoped@luci-project-accounts.iam.gserviceaccount.com" {
		return nil
	}
	if user.Kind() != identity.Project {
		return errors.New(fmt.Sprintf("User %s needs to be a project", user.Value()))
	}
	return nil
}

// validateRunTaskRequest validates if the request is valid or not.
func validateRunTaskRequest(ctx context.Context, req *bbpb.RunTaskRequest) error {
	switch {
	case req.BuildId == "":
		return errors.New("build id is requred")
	case req.Target == "":
		return errors.New("backend target is requred")
	case req.Target != fmt.Sprintf("cloudbuild://%s", info.AppID(ctx)):
		return errors.New(fmt.Sprintf("target %s is invalid", req.Target))
	default:
		return nil
	}
}

// createCloudBuildFromRequest builds a cloudbuildpb.Build object based on the bbpb.RunTaskRequest.
func createCloudBuildFromRequest(ctx context.Context, req *bbpb.RunTaskRequest) (*cloudbuildpb.Build, error) {
	buildSteps := []*cloudbuildpb.BuildStep{
		steps.DownloadAgent(req.Agent),
		steps.RunCallPrepareAgentScript(req.Secrets),
		steps.RunAgent(req.AgentArgs),
	}

	build := &cloudbuildpb.Build{
		Steps: buildSteps,
		Tags:  []string{fmt.Sprintf("buildbucket_id_%s", req.BuildId)},
		Options: &cloudbuildpb.BuildOptions{
			MachineType: cloudbuildpb.BuildOptions_E2_HIGHCPU_8,
			Logging:     cloudbuildpb.BuildOptions_CLOUD_LOGGING_ONLY,
		},
		// ServiceAccount: "projects/uci-token-server-dev/serviceAccounts/adhoc-testing@luci-token-server-dev.iam.gserviceaccount.com",
	}
	return build, nil
}

func updateBuildTaskEntity(ctx context.Context, req *bbpb.RunTaskRequest, updateID int64, cloudBuildID, cloudBuildName string) error {
	buildTask := &model.BuildTask{
		ID:                 fmt.Sprintf("%s:%s", req.RequestId, req.BuildId),
		RunTaskRequestID:   req.RequestId,
		BuildbucketBuildID: req.BuildId,
		CloudBuildID:       cloudBuildID,
		CloudBuildName:     cloudBuildName,
		LastUpdateID:       updateID,
	}
	return datastore.Put(ctx, buildTask)
}

func maybeGetExistingTask(ctx context.Context, req *bbpb.RunTaskRequest, client *cloudbuild.Client, projectID string) (*bbpb.Task, error) {
	// First check if there is a BuildTaskEntity saved.
	idempotencyKey := fmt.Sprintf("%s:%s", req.RequestId, req.BuildId)
	buildTask := &model.BuildTask{
		ID: idempotencyKey,
	}
	err := datastore.Get(ctx, buildTask)
	switch {
	case err == datastore.ErrNoSuchEntity:
		it := client.ListBuilds(ctx, &cloudbuildpb.ListBuildsRequest{
			ProjectId: projectID,
			Filter:    fmt.Sprintf("Tag:%s", idempotencyKey),
		})
		if it.PageInfo().Remaining() == 0 {
			return nil, nil
		}
		for {
			// There should only be one build.
			build, err := it.Next()
			if err != nil {
				return nil, errors.Annotate(err, "failed to iterate").Err()
			}
			if build != nil {
				updateID := clock.GetSystemClock().Now().UnixMicro()
				if err := updateBuildTaskEntity(ctx, req, updateID, build.Id, build.Name); err != nil {
					return nil, appstatus.Errorf(codes.Internal, "failed to save entity in datstore again: %s", err)
				}
				return common.ConvertCloudBuildToBuildbucketTask(build, updateID, projectID), nil
			}
			break
		}
		return nil, nil
	case err != nil:
		return nil, errors.Annotate(err, "error with getting datastore entity").Err()
	case err == nil:
		// If so, call GetBuild to get the cloud build and return the associated task.
		build, err := client.GetBuild(ctx, &cloudbuildpb.GetBuildRequest{
			Name:      buildTask.CloudBuildName,
			Id:        buildTask.CloudBuildID,
			ProjectId: projectID,
		})
		if err != nil {
			return nil, errors.Annotate(err, "failed to get cloud build").Err()
		}
		return common.ConvertCloudBuildToBuildbucketTask(build, buildTask.LastUpdateID, projectID), nil
	}
	return nil, nil
}

// RunTask creates a CloudBuild build and returns the task object to buildbucket.
func (*TaskBackend) RunTask(ctx context.Context, req *bbpb.RunTaskRequest) (*bbpb.RunTaskResponse, error) {
	logging.Infof(ctx, "Got RunTaskRequest: %v", req)
	// Validate Authentication of RPC Caller
	if err := validateAuth(ctx, req.Realm); err != nil {
		return nil, appstatus.Errorf(codes.Unauthenticated, "user does not have permission to call RunTask: %s", err)
	}

	// Validate Request
	if err := validateRunTaskRequest(ctx, req); err != nil {
		return nil, appstatus.BadRequest(err)
	}
	projectID := info.AppID(ctx)
	// Create Cloud Build Client
	client, err := cloudbuild.NewClient(ctx)
	if err != nil {
		return nil, appstatus.Errorf(codes.Internal, "failed to create cloud build client: %s", err)
	}
	defer client.Close()

	// Try to see if a cloud build has been created already.
	// This ensures idempotentcy for this RPC.
	task, err := maybeGetExistingTask(ctx, req, client, projectID)
	if err != nil {
		return nil, appstatus.Errorf(codes.Internal, "failed idempotency check: %s", err)
	}
	if task != nil {
		return &bbpb.RunTaskResponse{
			Task: task,
		}, nil
	}

	// Create and run a Build based on the RunTaskRequest.
	cloudBuild, err := createCloudBuildFromRequest(ctx, req)
	if err != nil {
		return nil, appstatus.Errorf(codes.Internal, "failed to format build on from request: %s", err)
	}
	createBuildReq := &cloudbuildpb.CreateBuildRequest{
		ProjectId: projectID,
		Build:     cloudBuild,
	}
	resp, err := client.CreateBuild(ctx, createBuildReq)
	if err != nil {
		return nil, appstatus.Errorf(codes.Internal, "failed to create build on cloud build: %s", err)
	}
	buildOpMetadata := &cloudbuildpb.BuildOperationMetadata{}
	if err := resp.Metadata.UnmarshalTo(buildOpMetadata); err != nil {
		return nil, appstatus.Errorf(codes.Internal, "failed to unmarshal build response: %s", err)
	}
	updateID := clock.GetSystemClock().Now().UnixMicro()
	if err := updateBuildTaskEntity(ctx, req, updateID, buildOpMetadata.Build.Id, buildOpMetadata.Build.Name); err != nil {
		return nil, appstatus.Errorf(codes.Internal, "failed to save entity in datstore: %s", err)
	}
	return &bbpb.RunTaskResponse{
		Task: common.ConvertCloudBuildToBuildbucketTask(buildOpMetadata.Build, updateID, projectID),
	}, nil
}
