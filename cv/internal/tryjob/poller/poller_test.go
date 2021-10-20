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

package poller

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"testing"

	"cloud.google.com/go/pubsub"

	v1 "go.chromium.org/luci/common/api/buildbucket/buildbucket/v1"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/cv/internal/common/messagepump"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/cv/internal/tryjob"

	. "github.com/smartystreets/goconvey/convey"
)

func mockBuildNotification(id int64) *pubsub.Message {
	buildJSON, _ := json.Marshal(buildMessage{Build: &v1.LegacyApiCommonBuildMessage{Id: id}, Hostname: "cr-buildbucket.appspot.com"})
	return &pubsub.Message{Data: []byte(base64.StdEncoding.EncodeToString(buildJSON))}
}

func TestGetBuildIDFromPubsubMessage(t *testing.T) {
	t.Parallel()
	Convey("works", t, func() {
		So(getBuildIDFromPubsubMessage(context.TODO(), mockBuildNotification(123456789)),
			ShouldEqual,
			tryjob.MustBuildbucketID("cr-buildbucket.appspot.com", 123456789))
	})
	Convey("no ID", t, func() {
		buildJSON, _ := json.Marshal(&v1.LegacyApiBuildResponseMessage{Build: &v1.LegacyApiCommonBuildMessage{}})
		message := &pubsub.Message{Data: []byte(base64.StdEncoding.EncodeToString(buildJSON))}
		So(getBuildIDFromPubsubMessage(context.TODO(), message), ShouldEqual, tryjob.ExternalID(""))
	})
	Convey("no Build", t, func() {
		buildJSON, _ := json.Marshal(&v1.LegacyApiBuildResponseMessage{})
		message := &pubsub.Message{Data: []byte(base64.StdEncoding.EncodeToString(buildJSON))}
		So(getBuildIDFromPubsubMessage(context.TODO(), message), ShouldEqual, tryjob.ExternalID(""))
	})
}

func TestEnqueuer(t *testing.T) {
	t.Parallel()

	Convey("poller works", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()
		ct.TQDispatcher.RegisterTaskClass(tq.TaskClass{
			ID:        "batch-tryjob-update",
			Prototype: &tryjob.UpdateTryjobsTask{},
			Kind:      tq.FollowsContext,
			Queue:     "batch-tryjob-update"})

		nqr := batchTryjobUpdateEnqueuer{tqd: ct.TQDispatcher}
		pump := &messagepump.MessagePump{
			Filter:       func(c context.Context, m *pubsub.Message) (bool, error) { return true, nil },
			ProcessBatch: nqr.enqueue,
			ProjectID:    "some-project",
			SubID:        "some-sub-id",
			CronEndpoint: "/mock/path",
		}
		So(pump.Validate(), ShouldBeNil)
		Convey("with one build", func() {
			pump.MockPoll(ctx, []*pubsub.Message{
				mockBuildNotification(1),
			})

			So(ct.TQ.Tasks(), ShouldHaveLength, 1)
		})

		Convey("with a hundred builds", func() {
			notifications := make([]*pubsub.Message, 100)
			for i := range notifications {
				notifications[i] = mockBuildNotification(int64(i))
			}
			pump.MockPoll(ctx, notifications)
			So(ct.TQ.Tasks(), ShouldHaveLength, 5)
		})

	})
}
