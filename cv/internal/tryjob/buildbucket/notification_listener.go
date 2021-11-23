// Copyright 2021 The LUCI Authors.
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

// package buildbucket implements a listener to periodically receive pubsub
// notifications from buildbucket regarding tryjobs that CV may care about.
package buildbucket

import (
	"context"
	"encoding/base64"
	"encoding/json"

	"cloud.google.com/go/pubsub"

	v1pb "go.chromium.org/luci/common/api/buildbucket/buildbucket/v1"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/tq"

	pubsubutils "go.chromium.org/luci/cv/internal/common/pubsub"
	"go.chromium.org/luci/cv/internal/tryjob"
	"go.chromium.org/luci/cv/internal/tryjob/updater"
)

// NewBuildbucketListener creates a pullig batch processor that pulls BB build
// notifications from the pubsub subscription specified by projectID and subID,
// and when they concern a tryjob corresponding to one of our Runs, schedules
// tasks to notify the appropriate run manager.
func NewBuildbucketListener(tqd *tq.Dispatcher, projectID, subID string) (*pubsubutils.PullingBatchProcessor, error) {
	listener := &pubsubutils.PullingBatchProcessor{
		ProcessBatch: func(ctx context.Context, msgs []*pubsub.Message) error {
			notifications, err := getNotifications(ctx, msgs)
			if err != nil {
				return err
			}
			return updater.ScheduleUpdates(ctx, notifications, tqd)
		},
		ProjectID: projectID,
		SubID:     subID,
	}
	return listener, listener.Validate()
}

type buildMessage struct {
	Build    *v1pb.LegacyApiCommonBuildMessage `json:"build"`
	Hostname string                            `json:"hostname"`
}

// getNotifications converts pubsub messages received from buildbucket's global build topic into
// TryjobNotifications.
func getNotifications(ctx context.Context, msgs []*pubsub.Message) ([]*updater.TryjobNotification, error) {
	ret := make([]*updater.TryjobNotification, 0, len(msgs))
	for _, msg := range msgs {
		var eid tryjob.ExternalID
		eid, err := getBuildIDFromPubsubMessage(ctx, msg)
		if err != nil {
			return ret, err
		}
		ret = append(ret, &updater.TryjobNotification{ExternalID: eid, Dismiss: msg.Ack, Retry: msg.Nack})
	}
	return ret, nil
}

func getBuildIDFromPubsubMessage(ctx context.Context, msg *pubsub.Message) (tryjob.ExternalID, error) {
	buildJSON, err := base64.StdEncoding.DecodeString(string(msg.Data))
	if err != nil {
		return "", errors.Annotate(err, "while decoding pubsub message").Err()
	}
	build := &buildMessage{}
	if err := json.Unmarshal([]byte(buildJSON), build); err != nil {
		return "", errors.Annotate(err, "while unmarshalling build notification").Err()
	}

	if build.Build == nil || build.Hostname == "" || build.Build.Id == 0 {
		return "", errors.Reason("missing build details in pubsub message: %s", buildJSON).Err()
	}
	return tryjob.BuildbucketID(build.Hostname, build.Build.Id)
}
