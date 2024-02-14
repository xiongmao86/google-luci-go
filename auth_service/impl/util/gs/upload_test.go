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

package gs

import (
	"context"
	"testing"

	"github.com/golang/mock/gomock"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/gcloud/gs"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/server/auth/service/protocol"

	. "github.com/smartystreets/goconvey/convey"
)

func TestUploadAuthDB(t *testing.T) {
	t.Parallel()

	Convey("Upload AuthDB", t, func() {
		ctx := memory.Use(context.Background())

		// Set up mock GS client
		ctl := gomock.NewController(t)
		defer ctl.Finish()
		mockClient := NewMockedClient(ctx, ctl)
		ctx = mockClient.Ctx

		// Define expected client calls.
		mockClient.Client.EXPECT().WriteFile(gomock.Any(),
			gs.Path("qwerty/uiop/V2latest.db"), "application/protobuf",
			gomock.Any(), gomock.Any()).Times(1)
		mockClient.Client.EXPECT().WriteFile(gomock.Any(),
			gs.Path("qwerty/uiop/V2latest.json"), "application/json",
			gomock.Any(), gomock.Any()).Times(1)
		mockClient.Client.EXPECT().Close().Times(1)

		// Upload the AuthDB to GS.
		signedAuthDB := &protocol.SignedAuthDB{}
		rev := &protocol.AuthDBRevision{
			PrimaryId: "chrome-infra-auth-test",
			AuthDbRev: 1234,
		}
		readers := stringset.NewFromSlice("someone@example.com", "a@b.com")
		err := UploadAuthDB(ctx, signedAuthDB, rev, readers, true)
		So(err, ShouldBeNil)
	})
}
