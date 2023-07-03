// Copyright 2023 The LUCI Authors.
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

package baselines

import (
	"testing"

	. "github.com/smartystreets/goconvey/convey"

	. "go.chromium.org/luci/common/testing/assertions"
	"go.chromium.org/luci/server/span"

	"go.chromium.org/luci/resultdb/internal/testutil"
	"go.chromium.org/luci/resultdb/internal/testutil/insert"
)

func TestRead(t *testing.T) {
	Convey(`Invalid`, t, func() {
		ctx := testutil.SpannerTestContext(t)
		ctx, cancel := span.ReadOnlyTransaction(ctx)
		defer cancel()

		Convey(`Not Found`, func() {
			_, err := Read(ctx, "chromium", "try:linux-rel")
			So(err, ShouldErrLike, NotFound)
		})

	})

	Convey(`Valid`, t, func() {
		ctx := testutil.SpannerTestContext(t)

		Convey(`Exists`, func() {
			expected := &Baseline{
				Project:    "chromium",
				BaselineID: "try:linux-rel",
			}
			testutil.MustApply(ctx, insert.Baseline(expected.Project, expected.BaselineID))

			ctx, cancel := span.ReadOnlyTransaction(ctx)
			defer cancel()
			res, err := Read(ctx, expected.Project, expected.BaselineID)
			So(err, ShouldBeNil)
			So(res.Project, ShouldEqual, expected.Project)
			So(res.BaselineID, ShouldEqual, expected.BaselineID)
		})
	})
}
