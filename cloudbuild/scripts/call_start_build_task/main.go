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

package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"

	secretmanager "cloud.google.com/go/secretmanager/apiv1"
	bbpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/cloudbuild/common"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/grpc/prpc"
	"go.chromium.org/luci/server/auth"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
)

// CreateProjectScopedPrpcClient creates a raw PRPC client for use with the specified host.
// This script will invoke the client's service (buildbucket in this case) with a Project-scoped identity.
// This function was copied from go.chromium.org/luci/buildbucket/appengine/internal/clients/raw_prpc.go
// but it should probably be moved to a more central place.
func CreateProjectScopedPrpcClient(ctx context.Context, host, project string) (client *prpc.Client, err error) {
	t, err := auth.GetRPCTransport(ctx, auth.AsProject, auth.WithProject(project))
	if err != nil {
		return nil, err
	}
	client = &prpc.Client{
		C:       &http.Client{Transport: t},
		Host:    host,
		Options: prpc.DefaultOptions(),
	}
	return
}

// This script calls Buildbucket's StartBuildTask RPC to start register and mark
// the task as started on buildbucket. It pulls task_id (cloud build id) and
// buildbucket id from ENV variables.
func mainImp(ctx context.Context) error {
	bbHost := os.Getenv("BUILDBUCKET_HOST")
	luciProject := os.Getenv("LUCI_PROJECT")
	taskID := os.Getenv("BUILD_ID")
	projectID := os.Getenv("PROJECT_ID")
	buildbucketIDStr := os.Getenv("BUILDBUCKET_ID")
	buildbucketID, err := strconv.ParseInt(buildbucketIDStr, 10, 64)
	if err != nil {
		return err
	}

	// Create a raw pRPC client
	rawPrpcClient, err := CreateProjectScopedPrpcClient(ctx, bbHost, luciProject)
	if err != nil {
		return err
	}

	bbClient := bbpb.NewBuildsClient(rawPrpcClient)
	req := &bbpb.StartBuildTaskRequest{
		// Use the taskID as requestID since this RPC can only be called once per cloud build.
		RequestId: taskID,
		BuildId:   buildbucketID,
		Task: &bbpb.Task{
			Id: &bbpb.TaskID{
				Target: fmt.Sprintf("cloudbuild://%s", projectID),
				Id:     taskID,
			},
			Link:     common.GenerateTaskLink(taskID, projectID),
			UpdateId: clock.GetSystemClock().Now().UnixMicro(),
			Status:   bbpb.Status_STARTED,
		},
	}

	// Create Cloud Secret Manager client
	secretClient, err := secretmanager.NewClient(ctx)
	if err != nil {
		return err
	}
	defer secretClient.Close()

	// Extract StartBuildTaskToken from secret manager. To do so, move some secret manager I/O to common/common.go.
	secretName := os.Getenv("START_BUILD_TASK_TOKEN_SECRET_NAME")
	secretPayload, err := common.AccessSecretFromCloudSecret(ctx, secretClient, secretName)
	if err != nil {
		return err
	}
	startBuildTaskToken := string(secretPayload.Data)

	headerMetadata := &metadata.MD{}
	headerMetadata.Append("x-buildbucket-token", startBuildTaskToken)
	resp, err := bbClient.StartBuildTask(ctx, req, grpc.Header(headerMetadata))
	if err != nil {
		return err
	}

	// Store secrets in secret manager as a byte object. This will be used in Create_BuildbucketAgentContext_Script.
	ctxSecret, err := common.CreateSecret(ctx, secretClient, "agent_context_secrets", projectID, buildbucketIDStr)
	if err != nil {
		return err
	}
	ctxSecretPayload, err := proto.Marshal(resp.Secrets)
	if err != nil {
		return err
	}
	err = common.StoreSecretInCloudSecret(ctx, secretClient, ctxSecret.Name, ctxSecretPayload)
	if err != nil {
		return err
	}

	// Store the pubsub topic in secret manager. Should probably use a database,
	// but oh well we already have the client init and this is a POC.
	pubsubSecret, err := common.CreateSecret(ctx, secretClient, "pubsub_topic", projectID, buildbucketIDStr)
	if err != nil {
		return err
	}
	err = common.StoreSecretInCloudSecret(ctx, secretClient, pubsubSecret.Name, []byte(resp.PubsubTopic))
	if err != nil {
		return err
	}
	return nil
}

func main() {
	ctx := context.Background()
	err := mainImp(ctx)
	if err != nil {
		logging.Errorf(ctx, err.Error())
	} else {
		logging.Infof(ctx, "Success")
	}
}
