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

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/cvtesting"

	. "github.com/smartystreets/goconvey/convey"
)

func TestGerritListener(t *testing.T) {
	t.Parallel()

	Convey("Listener", t, func() {
		ct := cvtesting.Test{Env: &common.Env{
			LogicalHostname: "luci-change-verifier.appspot.com",
		}}
		ctx, cancel := ct.SetUp()
		defer cancel()

		client, srv := mockPubSub(ctx)
		defer client.Close()
		defer srv.Close()
		sch := &testScheduler{}
		l := NewListener(client, sch)

		// create a test topic and subscription
		topic, err := client.CreateTopic(ctx, "topic_1")
		So(err, ShouldBeNil)
		_, err = client.CreateSubscription(ctx, "sub_id_1", pubsub.SubscriptionConfig{
			Topic: topic,
		})
		So(err, ShouldBeNil)

		Convey("Run stops if context cancelled", func() {
			ctx, cancel = context.WithTimeout(ctx, time.Second)
			l.Run(ctx)
			cancel()
		})
	})
}
