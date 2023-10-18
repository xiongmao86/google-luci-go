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
	"strings"

	cloudbuild "cloud.google.com/go/cloudbuild/apiv1"
	"cloud.google.com/go/cloudbuild/apiv1/v2/cloudbuildpb"
	secretmanager "cloud.google.com/go/secretmanager/apiv1"
	"cloud.google.com/go/secretmanager/apiv1/secretmanagerpb"
	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/info"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/server/auth"

	"go.chromium.org/luci/cloudbuild/common"
	"go.chromium.org/luci/cloudbuild/steps"

	bbpb "go.chromium.org/luci/buildbucket/proto"
)

// validateAuth ensures that Buildbucket is the only user calling RunTask.
func validateAuth(ctx context.Context, realm string) error {
	user := auth.CurrentIdentity(ctx)
	// Only buildbucket should be calling this RPC.
	if user.Kind() != identity.Service {
		return errors.New(fmt.Sprintf("User %s needs to be a service", user.Value()))
	}
	if !strings.Contains(user.Value(), "buildbucket") {
		return errors.New(fmt.Sprintf("User %s should only be buildbucket", user.Value()))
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
func CreateCloudBuildFromRequest(ctx context.Context, req *bbpb.RunTaskRequest) (*cloudbuildpb.Build, error) {
	buildSteps := []*cloudbuildpb.BuildStep{steps.DownloadDepotToolsStep}
	cipdSteps := steps.CreateCIPDSteps()
	for _, step := range cipdSteps {
		buildSteps = append(buildSteps, step)
	}
	buildSteps = append(buildSteps, steps.DownloadAgent(req.Agent))
	buildSteps = append(buildSteps, steps.RunStartBuildTaskScript(req.BuildId))
	buildSteps = append(buildSteps, steps.RunCreateBuildbucketAgentContextScript(req.BuildId))
	buildSteps = append(buildSteps, steps.RunAgent(req.AgentArgs))
	buildSteps = append(buildSteps, steps.SendUpdatePubsubScript(req.BuildId))

	build := &cloudbuildpb.Build{
		Source: &cloudbuildpb.Source{
			Source: &cloudbuildpb.Source_GitSource{
				GitSource: &cloudbuildpb.GitSource{
					Url:      "https://chromium.googlesource.com/infra/luci/luci-go",
					Revision: "a495f8fdf99da9c4dd64d6d0007f4e1af62ef991",
				},
			},
		},
		Steps: buildSteps,
		Tags:  []string{fmt.Sprintf("build_id_%s", req.BuildId)},
		Options: &cloudbuildpb.BuildOptions{
			MachineType: cloudbuildpb.BuildOptions_E2_HIGHCPU_8,
		},
	}
	return build, nil
}

// RunTask creates a CloudBuild build and returns the task object to buildbucket.
func (*TaskBackend) RunTask(ctx context.Context, req *bbpb.RunTaskRequest) (*bbpb.RunTaskResponse, error) {
	// Validate Authentication of RPC Caller
	if err := validateAuth(ctx, req.Realm); err != nil {
		return nil, appstatus.Errorf(codes.Unauthenticated, "user does not have permission to call RunTask: %s", err)
	}

	// Validate Request
	if err := validateRunTaskRequest(ctx, req); err != nil {
		return nil, appstatus.BadRequest(err)
	}

	// Craete Cloud Secret Manager client
	secretClient, err := secretmanager.NewClient(ctx)
	if err != nil {
		return nil, appstatus.Errorf(codes.Internal, "failed to create cloud secret manager client: %s", err)
	}
	defer secretClient.Close()

	projectID := info.AppID(ctx)
	// Create a  StartBuildTaskToken secret for this build in Secret Manager
	createSecretReq := &secretmanagerpb.CreateSecretRequest{
		Parent:   fmt.Sprintf("projects/%s", projectID),
		SecretId: fmt.Sprintf("start_build_task_token_%s", req.BuildId),
		Secret: &secretmanagerpb.Secret{
			Replication: &secretmanagerpb.Replication{
				Replication: &secretmanagerpb.Replication_Automatic_{
					Automatic: &secretmanagerpb.Replication_Automatic{},
				},
			},
		},
	}
	createSecretResp, err := secretClient.CreateSecret(ctx, createSecretReq)
	if err != nil || createSecretResp == nil {
		return nil, appstatus.Errorf(
			codes.Internal, "failed to create StartBuildTaskToken secret in cloud secret manager: %s", err)
	}

	// Now actually store the token with the newly created secret
	addSecretVersionReq := &secretmanagerpb.AddSecretVersionRequest{
		Parent: createSecretResp.Name,
		Payload: &secretmanagerpb.SecretPayload{
			Data: []byte(req.RegisterBackendTaskToken),
		},
	}
	_, err = secretClient.AddSecretVersion(ctx, addSecretVersionReq)
	if err != nil {
		return nil, appstatus.Errorf(
			codes.Internal, "failed to store StartBuildTaskToken in cloud secret manager: %s", err)
	}

	// Create Cloud Build Client
	client, err := cloudbuild.NewClient(ctx)
	if err != nil {
		return nil, appstatus.Errorf(codes.Internal, "failed to create cloud build client: %s", err)
	}
	defer client.Close()

	// Create and run a Build based on the RunTaskRequest.
	cloudBuild, err := CreateCloudBuildFromRequest(ctx, req)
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
	return &bbpb.RunTaskResponse{
		Task: &bbpb.Task{
			Id: &bbpb.TaskID{
				Id:     buildOpMetadata.Build.Id,
				Target: fmt.Sprintf("cloudbuild://%s", projectID),
			},
			Link:     common.GenerateTaskLink(buildOpMetadata),
			UpdateId: clock.GetSystemClock().Now().UnixMicro(),
			Status:   common.ConvertStatus(buildOpMetadata.Build.Status),
		},
	}, nil
}
