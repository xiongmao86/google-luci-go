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

package pubsub

import (
	"context"
	"testing"

	"github.com/golang/mock/gomock"

	"go.chromium.org/luci/gae/impl/memory"

	. "github.com/smartystreets/goconvey/convey"
)

func TestPubsubManagement(t *testing.T) {
	t.Parallel()

	Convey("Pubsub works", t, func() {
		ctx := memory.Use(context.Background())

		// Set up mock Pubsub client
		ctl := gomock.NewController(t)
		defer ctl.Finish()
		mockClient := NewMockedClient(ctx, ctl)
		ctx = mockClient.Ctx

		Convey("IsAuthorizedSubscriber works", func() {
			// Define expected client calls.
			mockClient.Client.EXPECT().IsAuthorizedSubscriber(gomock.Any(), "user:someone@example.com").Times(1)
			mockClient.Client.EXPECT().Close().Times(1)

			_, err := IsAuthorizedSubscriber(ctx, "someone@example.com")
			So(err, ShouldBeNil)
		})

		Convey("AuthorizeSubscriber works", func() {
			// Define expected client calls.
			mockClient.Client.EXPECT().AuthorizeSubscriber(gomock.Any(), "user:someone@example.com").Times(1)
			mockClient.Client.EXPECT().Close().Times(1)

			So(AuthorizeSubscriber(ctx, "someone@example.com"), ShouldBeNil)
		})

		Convey("DeauthorizeSubscriber works", func() {
			// Define expected client calls.
			mockClient.Client.EXPECT().DeauthorizeSubscriber(gomock.Any(), "user:someone@example.com").Times(1)
			mockClient.Client.EXPECT().Close().Times(1)

			So(DeauthorizeSubscriber(ctx, "someone@example.com"), ShouldBeNil)
		})
	})
}
