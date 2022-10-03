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
	"time"

	"cloud.google.com/go/pubsub"
	"go.chromium.org/luci/cv/internal/changelist"
	listenerpb "go.chromium.org/luci/cv/settings/listener"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	"google.golang.org/protobuf/types/known/timestamppb"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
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

	Convey("gerritSubscriber", t, func() {
		ctx := memory.Use(context.Background())
		datastore.GetTestable(ctx).AutoIndex(true)
		datastore.GetTestable(ctx).Consistent(true)
		finder := &projectFinder{}

		client, srv := mockPubSub(ctx)
		defer func() { _ = client.Close() }()
		defer func() { _ = srv.Close() }()
		settings := &listenerpb.Settings_GerritSubscription{Host: "example.org"}

		Convey("create a reference to subscription", func() {
			sber := newGerritSubscriber(client, &testScheduler{}, finder, settings)
			So(sber.sub.ID(), ShouldEqual, "example.org")
			settings.SubscriptionId = "my-sub"
			sber = newGerritSubscriber(client, &testScheduler{}, finder, settings)
			So(sber.sub.ID(), ShouldEqual, "my-sub")

			Convey("with receive settings", func() {
				settings.ReceiveSettings = &listenerpb.Settings_ReceiveSettings{
					NumGoroutines:          defaultNumGoroutines + 1,
					MaxOutstandingMessages: defaultMaxOutstandingMessages + 1,
				}
				sber = newGerritSubscriber(client, &testScheduler{}, finder, settings)
				So(sber.sameReceiveSettings(settings.ReceiveSettings), ShouldBeTrue)
			})
		})

		Convey("sameGerritSubscriberSettings", func() {
			settings.ReceiveSettings = &listenerpb.Settings_ReceiveSettings{
				NumGoroutines:          1,
				MaxOutstandingMessages: 2,
			}
			sber := newGerritSubscriber(client, &testScheduler{}, finder, settings)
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
				settings.SubscriptionId = "new-sub"
				So(check(), ShouldBeFalse)
			})
			Convey("with different host", func() {
				settings.Host = "example.org"
				settings.SubscriptionId = "example-sub"
				sber := newGerritSubscriber(client, &testScheduler{}, finder, settings)

				// same subscription ID, but different host.
				settings.Host = "example-2.org"
				So(sameGerritSubscriberSettings(sber, settings), ShouldBeFalse)
			})
		})

		Convey("processes", func() {
			sch := &testScheduler{}
			sber := newGerritSubscriber(client, sch, finder, settings)
			msg := &pubsub.Message{}
			createTestLUCIProject(ctx, "chromium", "https://example.org/", "abc/foo")
			payload := []byte(`{
				"name": "projects/project/repos/abc/foo",
				"url": "https://example.org/p/project/r/abc/foo",
				"eventTime": "2022-10-03T16:47:53.728031Z",
				"refUpdateEvent": {
					"email": "someone@example.org",
					"refUpdates": {
						"refs/changes/1/123/meta": {
							"refName": "refs/changes/1/123/meta",
							"updateType": "UPDATE_FAST_FORWARD",
							"oldId": "deaf",
							"newId": "feas"
						}
					}
				}
			}`)

			Convey("empty", func() {
				sber.proc.process(ctx, msg)
				So(sch.tasks, ShouldHaveLength, 0)
			})
			Convey("message from an unwatched repo", func() {
				msg.Data = payload
				sber.proc.process(ctx, msg)
				So(sch.tasks, ShouldHaveLength, 0)
			})
			Convey("message from a watched repo", func() {
				finder.reload([]string{"chromium"})
				msg.Data = payload
				sber.proc.process(ctx, msg)
				wantTS, _ := time.Parse(time.RFC3339, "2022-10-03T16:47:53.728031Z")
				So(sch.tasks, ShouldResembleProto, []*changelist.UpdateCLTask{
					{
						LuciProject: "chromium",
						ExternalId:  "gerrit/example.org/123",
						UpdatedHint: timestamppb.New(wantTS),
						Requester:   changelist.UpdateCLTask_PUBSUB_POLL,
					},
				})
			})
		})
	})
}
