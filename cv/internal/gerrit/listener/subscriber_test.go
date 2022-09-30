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
	"cloud.google.com/go/pubsub/pstest"
	"google.golang.org/api/option"
	"google.golang.org/grpc"

	. "github.com/smartystreets/goconvey/convey"
)

type testProcessor struct {
	handler func(context.Context, *pubsub.Message)
}

func (p *testProcessor) process(ctx context.Context, m *pubsub.Message) {
	p.handler(ctx, m)
}

func newTestProcesstor(h func(context.Context, *pubsub.Message)) *testProcessor {
	return &testProcessor{handler: h}
}

func mockPubSub(ctx context.Context) (*pubsub.Client, *pstest.Server) {
	srv := pstest.NewServer()
	client, err := pubsub.NewClient(ctx, "luci-change-verifier",
		option.WithEndpoint(srv.Addr),
		option.WithoutAuthentication(),
		option.WithGRPCDialOption(grpc.WithInsecure()))
	So(err, ShouldBeNil)
	return client, srv
}

func mockTopicSub(ctx context.Context, client *pubsub.Client, topicID, subID string) *pubsub.Topic {
	topic, err := client.CreateTopic(ctx, topicID)
	So(err, ShouldBeNil)
	_, err = client.CreateSubscription(ctx, subID, pubsub.SubscriptionConfig{Topic: topic})
	So(err, ShouldBeNil)
	return topic
}

func TestSubscriber(t *testing.T) {
	t.Parallel()

	Convey("Subscriber", t, func() {
		ctx := context.Background()
		client, srv := mockPubSub(ctx)
		defer func() { _ = client.Close() }()
		defer func() { _ = srv.Close() }()
		topic := mockTopicSub(ctx, client, "topic_1", "sub_id_1")
		sber := &subscriber{
			sub: client.Subscription("sub_id_1"),
			proc: &testProcessor{handler: func(_ context.Context, m *pubsub.Message) {
				m.Ack()
			}},
		}

		Convey("starts", func() {
			ch := make(chan bool)
			sber.proc = &testProcessor{handler: func(_ context.Context, m *pubsub.Message) {
				ch <- true
				close(ch)
				m.Ack()
			}}

			So(sber.isStopped(), ShouldBeTrue)
			<-sber.start(ctx)
			So(sber.isStopped(), ShouldBeFalse)

			// publish a sample message and wait until it gets processed.
			_, err := topic.Publish(ctx, &pubsub.Message{}).Get(ctx)
			So(err, ShouldBeNil)
			var processed bool
			select {
			case processed = <-ch:
			case <-time.After(10 * time.Second):
			}
			So(processed, ShouldBeTrue)
		})

		Convey("fails", func() {
			Convey("if subscription doesn't exist", func() {
				sber.sub = client.Subscription("sub_does_not_exist")
				<-sber.start(ctx)
				So(sber.isStopped(), ShouldBeTrue)
			})
		})

		Convey("stops", func() {
			So(sber.isStopped(), ShouldBeTrue)
			<-sber.stop(ctx)
			<-sber.start(ctx)
			So(sber.isStopped(), ShouldBeFalse)
			<-sber.stop(ctx)
			So(sber.isStopped(), ShouldBeTrue)
		})
	})
}
