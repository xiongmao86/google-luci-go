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
	"encoding/json"

	"cloud.google.com/go/pubsub"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/swarming/server/clients"
	taskdefs "go.chromium.org/luci/swarming/server/tasks/defs"
)

// PubSubNotification defines the message schema for Swarming to send the task
// completion PubSub message.
type PubSubNotification struct {
	TaskID   string `json:"task_id"`
	Userdata string `json:"userdata"`
}

// SendPubSubMsg sends the notification about a task completion.
// For fatal errors, it will return with a tq.Fatal tag.
// For retryable errors, a transient.Tag will be applied.
func SendPubSubMsg(ctx context.Context, t *taskdefs.PubSubNofityTask) error {
	logging.Debugf(ctx, "Received a PubSubNotify task - payload: %+v", t)

	cloudProj, topicID, err := clients.ParsePubSubTopicName(t.GetTopic())
	if err != nil {
		return tq.Fatal.Apply(err)
	}

	creds, err := auth.GetPerRPCCredentials(ctx, auth.AsSelf, auth.WithScopes(auth.CloudOAuthScopes...))
	if err != nil {
		return errors.Annotate(err, "failed to get AsSelf credentails").Tag(transient.Tag).Err()
	}
	psClient, err := clients.NewPubsubClient(ctx, cloudProj, creds)
	if err != nil {
		return errors.Annotate(err, "failed to create a pubsub client").Tag(transient.Tag).Err()
	}
	defer psClient.Close()

	topic := psClient.Topic(topicID)
	defer topic.Stop()
	data, err := json.MarshalIndent(&PubSubNotification{
		TaskID:   t.TaskId,
		Userdata: t.Userdata,
	}, "", "  ")
	if err != nil {
		return errors.Annotate(err, "cannot compose the pubsub msg").Tag(transient.Tag).Err()
	}
	psMsg := &pubsub.Message{
		Data: data,
	}
	if t.AuthToken != "" {
		psMsg.Attributes = map[string]string{"auth_token": t.AuthToken}
	}
	result := topic.Publish(ctx, psMsg)
	_, err = result.Get(ctx)
	// TODO(b/325342884): Add a ts_mon_metric to record the pubsub latency.
	return errors.Annotate(err, "failed to publish the msg to %s", t.Topic).Tag(transient.Tag).Err()
}
