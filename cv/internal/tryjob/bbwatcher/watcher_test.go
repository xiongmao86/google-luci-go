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

package bbwatcher

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"testing"
	"time"

	"cloud.google.com/go/pubsub"
	"cloud.google.com/go/pubsub/pstest"
	pubsubpb "google.golang.org/genproto/googleapis/pubsub/v1"

	v1 "go.chromium.org/luci/common/api/buildbucket/buildbucket/v1"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/cv/internal/common"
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
		eid, err := getBuildIDFromPubsubMessage(context.TODO(), mockBuildNotification(123456789))
		So(err, ShouldBeNil)
		So(eid, ShouldEqual, tryjob.MustBuildbucketID("cr-buildbucket.appspot.com", 123456789))
	})
	Convey("no ID", t, func() {
		buildJSON, _ := json.Marshal(&v1.LegacyApiBuildResponseMessage{Build: &v1.LegacyApiCommonBuildMessage{}})
		message := &pubsub.Message{Data: []byte(base64.StdEncoding.EncodeToString(buildJSON))}
		eid, err := getBuildIDFromPubsubMessage(context.TODO(), message)
		So(err, ShouldBeError)
		So(eid, ShouldEqual, tryjob.ExternalID(""))

	})
	Convey("no Build", t, func() {
		buildJSON, _ := json.Marshal(&v1.LegacyApiBuildResponseMessage{})
		message := &pubsub.Message{Data: []byte(base64.StdEncoding.EncodeToString(buildJSON))}
		eid, err := getBuildIDFromPubsubMessage(context.TODO(), message)
		So(err, ShouldBeError)
		So(eid, ShouldEqual, tryjob.ExternalID(""))
	})
}

func TestIngestBuildNotifications(t *testing.T) {
	Convey("IngestBuildNotifications works", t, func() {
		// Init test.
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()

		relevant := mockBuildNotification(123456789)
		eid, _ := getBuildIDFromPubsubMessage(ctx, relevant)
		entity := &tryjob.TryjobMap{ExternalID: eid, InternalID: common.TryjobID(rand.Int63())}
		So(datastore.Put(ctx, entity), ShouldBeNil)
		irrelevant := mockBuildNotification(404404404404)

		ct.TQDispatcher.RegisterTaskClass(tq.TaskClass{
			Prototype: &tryjob.UpdateTryjobTask{},
			Queue:     "some-queue",
			ID:        "update-tryjob-task",
			Kind:      tq.NonTransactional,
		})
		So(ingestBuildNotifications(ctx, []*pubsub.Message{relevant, irrelevant}, ct.TQDispatcher), ShouldBeNil)

		tasks := ct.TQ.Tasks()
		So(tasks, ShouldHaveLength, 1)
		So(tasks[0].Payload.(*tryjob.UpdateTryjobTask).ExternalId, ShouldEqual, eid)
		So(tasks[0].Payload.(*tryjob.UpdateTryjobTask).TryjobId, ShouldNotBeZeroValue)
	})
}

func TestWatcher(t *testing.T) {
	topicID, projID, subID := "all-builds", "some-project", "some-sub-id"
	subName := fmt.Sprintf("projects/%s/subscriptions/%s", projID, subID)
	topicName := fmt.Sprintf("projects/%s/topics/%s", projID, topicID)

	Convey("watcher works", t, func() {
		// Init test.
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()

		// Use a fast clock for this test
		fc := testclock.NewFastClock(time.Now(), 600)
		defer fc.Close()
		ct.Clock = fc
		ctx = clock.Set(ctx, ct.Clock)

		// Start test pubsub, create topic and subscription.
		psSrv := pstest.NewServer()
		defer psSrv.Close()
		os.Setenv("PUBSUB_EMULATOR_HOST", psSrv.Addr)
		psSrv.GServer.CreateTopic(ctx, &pubsubpb.Topic{Name: topicName})
		_, _ = psSrv.GServer.CreateSubscription(ctx, &pubsubpb.Subscription{
			Name:               subName,
			Topic:              topicName,
			AckDeadlineSeconds: 10,
		})

		// Run the watcher on a separate goroutine, use a channel to wait for it.
		watcher, _ := New(ct.TQDispatcher, projID, subID)
		watcherDone := make(chan interface{})
		var watcherErr error
		go func() {
			watcherErr = watcher.Process(ctx)
			close(watcherDone)
		}()

		Convey("with a thousand builds", func() {
			// Create a thousand builds, only ten of which are relevant.
			relevantTryjobID := int64(1000)
			for i := 1; i <= 1000; i++ {
				n := mockBuildNotification(int64(i))
				if i%100 == 7 {
					eid, _ := getBuildIDFromPubsubMessage(ctx, n)
					relevantTryjobID++
					entity := &tryjob.TryjobMap{ExternalID: eid, InternalID: common.TryjobID(relevantTryjobID)}
					So(datastore.Put(ctx, entity), ShouldBeNil)
				}
				psSrv.Publish(topicName, n.Data, nil)
			}

			<-watcherDone
			So(watcherErr, ShouldBeNil)

			tasks := ct.TQ.Tasks().Payloads()
			So(len(tasks), ShouldEqual, 10)
			for _, pl := range tasks {
				t := pl.(*tryjob.UpdateTryjobTask)
				So(t.ExternalId, ShouldStartWith, "buildbucket")
				So(t.ExternalId, ShouldEndWith, "7")
				So(t.TryjobId, ShouldBeGreaterThan, 1000)
				So(t.TryjobId, ShouldBeLessThanOrEqualTo, 1010)
			}
		})
	})
}
