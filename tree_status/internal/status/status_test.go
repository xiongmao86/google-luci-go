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

package status

import (
	"context"
	"testing"

	. "github.com/smartystreets/goconvey/convey"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/server/span"
	"go.chromium.org/luci/tree_status/internal/testutil"
	pb "go.chromium.org/luci/tree_status/proto/v1"
)

func TestCreate(t *testing.T) {
	t.Parallel()

	ctx := testutil.SpannerTestContext(t)
	now := testclock.TestRecentTimeUTC
	Convey("Create", t, func() {
		status := &Status{
			Status:     pb.GeneralState_OPEN,
			Message:    "Tree is open!",
			CreateUser: "user1",
			CreateTime: now,
		}
		_, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
			Create(ctx, "chromium", "chromium", status)
			return nil
		})
		So(err, ShouldBeNil)
		fetched, err := GetLatest(span.Single(ctx), "chromium", "chromium")
		So(err, ShouldBeNil)
		So(fetched, ShouldEqual, status)
	})
}
