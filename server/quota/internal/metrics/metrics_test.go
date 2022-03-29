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

package metrics

import (
	"context"
	"testing"
	"time"

	"go.chromium.org/luci/common/tsmon"
	"go.chromium.org/luci/gae/impl/memory"

	. "github.com/smartystreets/goconvey/convey"
)

func TestMetrics(t *testing.T) {
	t.Parallel()

	Convey("TestMetrics", t, func() {
		ctx, _ := tsmon.WithDummyInMemory(memory.Use(context.Background()))
		s := tsmon.Store(ctx)

		Convey("InsufficientQuota", func() {
			InsufficientQuota(ctx)
			So(s.Get(ctx, insufficientQuota, time.Time{}, nil).(int64), ShouldEqual, 1)

			InsufficientQuota(ctx)
			So(s.Get(ctx, insufficientQuota, time.Time{}, nil).(int64), ShouldEqual, 2)
		})

		Convey("UpdateQuota", func() {
			UpdateQuota(ctx, 2)
			So(s.Get(ctx, updateQuota, time.Time{}, nil).(int64), ShouldEqual, 2)

			UpdateQuota(ctx, 2)
			So(s.Get(ctx, updateQuota, time.Time{}, nil).(int64), ShouldEqual, 4)
		})
	})
}
