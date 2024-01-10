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
	"time"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/server/span"

	"go.chromium.org/luci/tree_status/internal/testutil"
	pb "go.chromium.org/luci/tree_status/proto/v1"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestStatusTable(t *testing.T) {
	Convey("Create", t, func() {
		ctx := testutil.SpannerTestContext(t)
		status := newStatusBuilder().Build()

		_, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
			Create(ctx, "chromium", "chromium", status)
			return nil
		})

		So(err, ShouldBeNil)
		fetched, err := GetLatest(span.Single(ctx), "chromium", "chromium")
		So(err, ShouldBeNil)
		So(fetched, ShouldEqual, status)
	})

	Convey("Get", t, func() {
		ctx := testutil.SpannerTestContext(t)
		status := newStatusBuilder().CreateInDB(ctx)

		fetched, err := Get(span.Single(ctx), "chromium", "chromium", status.CreateTime)

		So(err, ShouldBeNil)
		So(fetched, ShouldEqual, status)
	})

	Convey("GetNotPresent", t, func() {
		ctx := testutil.SpannerTestContext(t)
		_ = newStatusBuilder().CreateInDB(ctx)

		_, err := Get(span.Single(ctx), "chromium", "chromium", testclock.TestRecentTimeUTC)

		So(err, ShouldErrLike, "not found")
	})

	Convey("GetLatest", t, func() {
		ctx := testutil.SpannerTestContext(t)
		expected := newStatusBuilder().WithMessage("newer").WithCreateTime(testclock.TestRecentTimeUTC).CreateInDB(ctx)
		_ = newStatusBuilder().WithMessage("older").WithCreateTime(testclock.TestTimeUTC).CreateInDB(ctx)

		fetched, err := GetLatest(span.Single(ctx), "chromium", "chromium")

		So(err, ShouldBeNil)
		So(fetched, ShouldEqual, expected)
	})

	Convey("GetLatestNotPresent", t, func() {
		ctx := testutil.SpannerTestContext(t)

		_, err := GetLatest(span.Single(ctx), "chromium", "chromium")

		So(err, ShouldErrLike, "tree has no status values")
	})

	Convey("ListEmpty", t, func() {
		ctx := testutil.SpannerTestContext(t)

		actual, hasNextPage, err := List(span.Single(ctx), "chromium", "chromium", nil)

		So(err, ShouldBeNil)
		So(actual, ShouldHaveLength, 0)
		So(hasNextPage, ShouldBeFalse)
	})

	Convey("List", t, func() {
		ctx := testutil.SpannerTestContext(t)
		newer := newStatusBuilder().WithMessage("newer").WithCreateTime(testclock.TestRecentTimeUTC).CreateInDB(ctx)
		older := newStatusBuilder().WithMessage("older").WithCreateTime(testclock.TestTimeUTC).CreateInDB(ctx)

		actual, hasNextPage, err := List(span.Single(ctx), "chromium", "chromium", nil)

		So(err, ShouldBeNil)
		So(actual, ShouldHaveLength, 2)
		So(actual, ShouldEqual, []*Status{newer, older})
		So(hasNextPage, ShouldBeFalse)
	})

	Convey("ListPaginated", t, func() {
		ctx := testutil.SpannerTestContext(t)
		newer := newStatusBuilder().WithMessage("newer").WithCreateTime(testclock.TestRecentTimeUTC).CreateInDB(ctx)
		older := newStatusBuilder().WithMessage("older").WithCreateTime(testclock.TestTimeUTC).CreateInDB(ctx)

		firstPage, hasSecondPage, err1 := List(span.Single(ctx), "chromium", "chromium", &ListOptions{Offset: 0, Limit: 1})
		secondPage, hasThirdPage, err2 := List(span.Single(ctx), "chromium", "chromium", &ListOptions{Offset: 1, Limit: 1})

		So(err1, ShouldBeNil)
		So(err2, ShouldBeNil)
		So(firstPage, ShouldEqual, []*Status{newer})
		So(secondPage, ShouldEqual, []*Status{older})
		So(hasSecondPage, ShouldBeTrue)
		So(hasThirdPage, ShouldBeFalse)
	})
}

type StatusBuilder struct {
	status Status
}

func newStatusBuilder() *StatusBuilder {
	return &StatusBuilder{status: Status{
		Status:     pb.GeneralState_OPEN,
		Message:    "Tree is open!",
		CreateUser: "user1",
		CreateTime: testclock.TestTimeUTC,
	}}
}

func (b *StatusBuilder) WithCreateTime(t time.Time) *StatusBuilder {
	b.status.CreateTime = t
	return b
}

func (b *StatusBuilder) WithMessage(message string) *StatusBuilder {
	b.status.Message = message
	return b
}

func (b *StatusBuilder) Build() *Status {
	return &b.status
}

func (b *StatusBuilder) CreateInDB(ctx context.Context) *Status {
	status := b.Build()
	_, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
		Create(ctx, "chromium", "chromium", status)
		return nil
	})
	So(err, ShouldBeNil)
	return status
}
