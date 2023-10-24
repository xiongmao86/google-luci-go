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
	"os"

	secretmanager "cloud.google.com/go/secretmanager/apiv1"
	bbpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/cloudbuild/common"
	"go.chromium.org/luci/common/logging"
	"google.golang.org/protobuf/proto"
)

// This script reads secrets from Cloud Secret Manager and writes them to
// /workplace/BuildbucketAgentContext.json so that CloudBuild can use it when
// calling bbagent.
func mainImp(ctx context.Context) error {
	taskID := os.Getenv("BUILD_ID")
	buildbucketIDStr := os.Getenv("BUILDBUCKET_ID")

	// Create Cloud Secret Manager client
	secretClient, err := secretmanager.NewClient(ctx)
	if err != nil {
		return err
	}
	defer secretClient.Close()

	// Extract agent secrets from secret manager.
	secretName := fmt.Sprintf("agent_context_secrets_%s", buildbucketIDStr)
	secretPayload, err := common.AccessSecretFromCloudSecret(ctx, secretClient, secretName)
	if err != nil {
		return err
	}

	buildSecrets := &bbpb.BuildSecrets{}
	err = proto.Unmarshal(secretPayload.Data, buildSecrets)
	if err != nil {
		return err
	}
	bbAgentContext := &bbpb.BuildbucketAgentContext{
		TaskId:  taskID,
		Secrets: buildSecrets,
	}

	// Write the file
	f, err := os.Open("/workplace/BuildbucketAgentContext.json")
	if err != nil {
		return err
	}
	defer f.Close()

	payload, err := proto.Marshal(bbAgentContext)
	if err != nil {
		return err
	}
	f.Write(payload)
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
