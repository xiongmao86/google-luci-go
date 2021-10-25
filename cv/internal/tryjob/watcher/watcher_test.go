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

package watcher

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"cloud.google.com/go/pubsub"
	"cloud.google.com/go/pubsub/pstest"
	psproto "google.golang.org/genproto/googleapis/pubsub/v1"

	"github.com/alicebob/miniredis/v2"

	v1 "go.chromium.org/luci/common/api/buildbucket/buildbucket/v1"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/sync/dispatcher"
	"go.chromium.org/luci/server/redisconn"
	"go.chromium.org/luci/server/tq"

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

func TestCheckBuildNotifications(t *testing.T) {
	Convey("checkBuildNotifications works", t, func() {
		// Init test.
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()

		// Start test redis.
		testRedisSrv := miniredis.NewMiniRedis()
		_ = testRedisSrv.Start()
		defer testRedisSrv.Close()
		ctx = redisconn.UsePool(ctx, redisconn.NewPool(testRedisSrv.Addr(), 0))

		relevant := mockBuildNotification(123456789)
		eid, _ := getBuildIDFromPubsubMessage(ctx, relevant)
		testRedisSrv.Set(tryjobRedisKey(eid), "test-tryjob-id")
		irrelevant := mockBuildNotification(404404404404)

		relevantChannel := make(chan interface{}, 2)

		checkBuildNotifications(ctx, []*pubsub.Message{relevant, irrelevant}, relevantChannel)
		close(relevantChannel)
		tti := <-relevantChannel
		So(tti.(string), ShouldEqual, "test-tryjob-id")
		tti, ok := <-relevantChannel
		So(ok, ShouldBeFalse)
		So(tti, ShouldBeNil)
	})
}
func TestTasksAdder(t *testing.T) {
	Convey("TasksAdder works", t, func() {
		// Init test.
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()

		ct.TQDispatcher.RegisterTaskClass(tq.TaskClass{
			ID:        "batch-tryjobs-update",
			Prototype: &tryjob.UpdateTryjobsTask{},
			Kind:      tq.NonTransactional,
			Queue:     "batch-tryjobs-update"})

		ctx = withTasksAdder(ctx, ct.TQDispatcher)

		adder := ctx.Value(tasksAdderContextKey).(*dispatcher.Channel)
		adder.C <- "test-tryjob-id"
		adder.CloseAndDrain(ctx)

		pl := ct.TQ.Tasks().Payloads()
		So(pl, ShouldHaveLength, 1)
		ids := pl[0].(*tryjob.UpdateTryjobsTask).Ids
		So(ids, ShouldHaveLength, 1)
		So(ids[0], ShouldEqual, "test-tryjob-id")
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

		// Start test redis.
		testRedisSrv := miniredis.NewMiniRedis()
		_ = testRedisSrv.Start()
		defer testRedisSrv.Close()
		ctx = redisconn.UsePool(ctx, redisconn.NewPool(testRedisSrv.Addr(), 0))

		// Start test pubsub, create topic and subscription.
		psSrv := pstest.NewServer()
		defer psSrv.Close()
		os.Setenv("PUBSUB_EMULATOR_HOST", psSrv.Addr)
		psSrv.GServer.CreateTopic(ctx, &psproto.Topic{Name: topicName})
		_, _ = psSrv.GServer.CreateSubscription(ctx, &psproto.Subscription{
			Name:               subName,
			Topic:              topicName,
			AckDeadlineSeconds: 10,
		})

		// Run the watcher on a separate goroutine, use a channel to wait for it.
		watcher, _ := New(ct.TQDispatcher, projID, subID)
		watcherDone := make(chan interface{})
		var watcherErr error
		go func() {
			watcherErr = watcher.Cron(ctx)
			close(watcherDone)
		}()

		Convey("with a thousand builds", func() {
			// Create a thousand builds, only one hundred of which are relevant.
			for i := 1; i < 1001; i++ {
				n := mockBuildNotification(int64(i))
				if i%10 == 7 { // Arbitrary.
					eid, _ := getBuildIDFromPubsubMessage(ctx, n)
					testRedisSrv.Set(tryjobRedisKey(eid), fmt.Sprintf("some-value-%d", i))
				}
				psSrv.Publish(topicName, n.Data, nil)
			}

			<-watcherDone
			So(watcherErr, ShouldBeNil)

			// The batch sizes are not deterministic, but must add up to 100.
			count := 0
			for _, pl := range ct.TQ.Tasks().Payloads() {
				t := pl.(*tryjob.UpdateTryjobsTask)
				count += len(t.Ids)
			}
			So(count, ShouldEqual, 100)
		})
	})
}
