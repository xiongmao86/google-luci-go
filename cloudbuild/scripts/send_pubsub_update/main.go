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
	"encoding/json"
	"fmt"
	"os"

	pubsub "cloud.google.com/go/pubsub/apiv1"
	"cloud.google.com/go/pubsub/apiv1/pubsubpb"
	secretmanager "cloud.google.com/go/secretmanager/apiv1"
	"go.chromium.org/luci/cloudbuild/common"
	"go.chromium.org/luci/common/logging"
)

func mainImp(ctx context.Context) error {
	buildbucketID := os.Getenv("BUILDBUCKET_ID")
	taskID := os.Getenv("BUILD_ID")
	updatePubsubTopic := os.Getenv("UPDATE_PUBSUB_TOPIC")
	topicSecretName := fmt.Sprintf("pubsub_topic_%s", buildbucketID)

	// Create Cloud Secret Manager client
	secretClient, err := secretmanager.NewClient(ctx)
	if err != nil {
		return err
	}
	defer secretClient.Close()

	// Retrieve pubsub topic from secret manager
	secretPayload, err := common.AccessSecretFromCloudSecret(ctx, secretClient, topicSecretName)
	if err != nil {
		return err
	}
	pubsubTopic := string(secretPayload.Data)

	pubsubClient, err := pubsub.NewPublisherClient(ctx)
	if err != nil {
		return err
	}

	// Prepare the pubsub message
	msg := common.UpdateMessage{
		BuildbucketPubsubTopic: pubsubTopic,
		TaskID:                 taskID,
		BuildID:                buildbucketID,
	}
	payload, err := json.Marshal(msg)
	req := &pubsubpb.PublishRequest{
		Topic: updatePubsubTopic,
		Messages: []*pubsubpb.PubsubMessage{
			{
				Data: payload,
			},
		},
	}

	// Send the pubsub message
	resp, err := pubsubClient.Publish(ctx, req)
	if err != nil {
		return err
	}
	for _, msgID := range resp.MessageIds {
		logging.Infof(ctx, fmt.Sprintf("Published message with ID: %s", msgID))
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
