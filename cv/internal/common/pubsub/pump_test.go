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

package pubsub

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"

	"cloud.google.com/go/pubsub"
	"cloud.google.com/go/pubsub/pstest"
	psproto "google.golang.org/genproto/googleapis/pubsub/v1"

	"go.chromium.org/luci/cv/internal/cvtesting"

	. "github.com/smartystreets/goconvey/convey"
)

func TestPullingBatchProcessor(t *testing.T) {
	Convey("PBP works", t, func() {
		// Init test.
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()

		// Start test pubsub, create topic and subscription.
		topicID, projID, subID := "all-builds", "some-project", "some-sub-id"
		subName := fmt.Sprintf("projects/%s/subscriptions/%s", projID, subID)
		topicName := fmt.Sprintf("projects/%s/topics/%s", projID, topicID)

		psSrv := pstest.NewServer()
		defer psSrv.Close()
		os.Setenv("PUBSUB_EMULATOR_HOST", psSrv.Addr)
		psSrv.GServer.CreateTopic(ctx, &psproto.Topic{Name: topicName})
		_, _ = psSrv.GServer.CreateSubscription(ctx, &psproto.Subscription{
			Name:               subName,
			Topic:              topicName,
			AckDeadlineSeconds: 10,
		})

		var precronruns, postcronruns int
		processed := make(chan *pubsub.Message, 1000)

		pump := &PullingBatchProcessor{
			PreCron: func(ctx context.Context) (context.Context, error) {
				precronruns++
				return ctx, nil
			},
			ProcessBatch: func(ctx context.Context, msgs []*pubsub.Message) error {
				for _, msg := range msgs {
					processed <- msg
				}
				return nil
			},
			PostCron: func(ctx context.Context) {
				postcronruns++
			},
			ProjectID: projID,
			SubID:     subID,
		}
		So(pump.Validate(), ShouldBeNil)

		ctx, pumpCancel := context.WithCancel(ctx)
		var pumpErr error
		go func() {
			pumpErr = pump.Cron(ctx)
			close(processed)
		}()

		const N = 100
		// Publish N distinct notifications.
		for i := 0; i < N; i++ {
			psSrv.Publish(topicName, []byte(fmt.Sprintf("%d", i)), nil)
		}

		// Receive exactly N distinct notifications.
		seen := make([]bool, N)
		for i := 0; i < N; i++ {
			m := <-processed
			mIdx, err := strconv.ParseInt(string(m.Data), 10, 32)
			So(err, ShouldBeNil)
			So(seen[mIdx], ShouldBeFalse)
			seen[mIdx] = true
		}
		pumpCancel()

		// Wait for the Cron to end.
		<-processed

		So(pumpErr, ShouldBeNil)
		So(precronruns, ShouldEqual, 1)
		So(postcronruns, ShouldEqual, 1)
	})
}
