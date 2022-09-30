// Copyright 2022 The LUCI Authors.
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

package listener

import (
	"context"
	"testing"

	"cloud.google.com/go/pubsub"
	"go.chromium.org/luci/cv/internal/changelist"
	listenerpb "go.chromium.org/luci/cv/settings/listener"

	. "github.com/smartystreets/goconvey/convey"
	//. "go.chromium.org/luci/common/testing/assertions"
)

type testScheduler struct {
	tasks []*changelist.UpdateCLTask
}

func (sch *testScheduler) Schedule(_ context.Context, t *changelist.UpdateCLTask) error {
	sch.tasks = append(sch.tasks, t)
	return nil
}

func TestGerrit(t *testing.T) {
	t.Parallel()

	Convey("newGerritSubscriber", t, func() {
		ctx := context.Background()
		client, srv := mockPubSub(ctx)
		defer client.Close()
		defer srv.Close()

		// create a test topic and subscription
		topic, err := client.CreateTopic(ctx, "topic_1")
		So(err, ShouldBeNil)
		_, err = client.CreateSubscription(ctx, "my-host", pubsub.SubscriptionConfig{
			Topic: topic,
		})
		So(err, ShouldBeNil)
		settings := &listenerpb.Settings_GerritSubscription{Host: "my-host"}

		Convey("create a subscription", func() {
			sber := newGerritSubscriber(client, &testScheduler{}, settings)
			So(sber.sub.ID(), ShouldEqual, "my-host")
			settings.SubscriptionId = "sub_id_1"
			sber = newGerritSubscriber(client, &testScheduler{}, settings)
			So(sber.sub.ID(), ShouldEqual, "sub_id_1")

			Convey("with receive settings", func() {
				settings.ReceiveSettings = &listenerpb.Settings_ReceiveSettings{
					NumGoroutines:          defaultNumGoroutines + 1,
					MaxOutstandingMessages: defaultMaxOutstandingMessages + 1,
				}
				sber = newGerritSubscriber(client, &testScheduler{}, settings)
				So(sber.sameReceiveSettings(settings.ReceiveSettings), ShouldBeTrue)
			})
		})

		Convey("sameGerritSubscriberSettings", func() {
			settings.ReceiveSettings = &listenerpb.Settings_ReceiveSettings{
				NumGoroutines:          1,
				MaxOutstandingMessages: 2,
			}
			sber := newGerritSubscriber(client, &testScheduler{}, settings)
			check := func() bool {
				return sameGerritSubscriberSettings(sber, settings)
			}
			So(check(), ShouldBeTrue)

			Convey("with different receiver settings", func() {
				settings.ReceiveSettings.NumGoroutines++
				So(check(), ShouldBeFalse)
				settings.ReceiveSettings.NumGoroutines--
				settings.ReceiveSettings.MaxOutstandingMessages++
				So(check(), ShouldBeFalse)
				settings.ReceiveSettings.MaxOutstandingMessages--
				So(check(), ShouldBeTrue)
			})
			Convey("with different subscription ID", func() {
				settings.Host = "my-host-1"
				So(check(), ShouldBeFalse)
				settings.Host = "my-host"
				So(check(), ShouldBeTrue)
				settings.SubscriptionId = "sub_id_abc"
				So(check(), ShouldBeFalse)
			})
		})
	})
}
