// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package bq

import (
	"context"
	"testing"
	"time"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
	"go.chromium.org/luci/server/tq"
	"go.chromium.org/luci/server/tq/tqtesting"
	taskspb "go.chromium.org/luci/swarming/proto/tasks"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
)

func init() {
	registerTQTasks()
}

func TestCreateExportTask(t *testing.T) {
	t.Parallel()

	Convey("With mocks", t, func() {
		setup := func() (context.Context, testclock.TestClock, *tqtesting.Scheduler) {
			ctx, tc := testclock.UseTime(context.Background(), testclock.TestRecentTimeUTC)
			ctx = memory.Use(ctx)
			ctx, skdr := tq.TestingContext(ctx, nil)
			return ctx, tc, skdr
		}
		Convey("Creates 4 ExportTasks", func() {
			ctx, tc, skdr := setup()
			start := tc.Now().Add(-3 * time.Minute).Truncate(time.Minute)
			state := ExportSchedule{
				Key:        exportScheduleKey(ctx, "foo"),
				NextExport: start,
			}
			err := datastore.Put(ctx, &state)
			So(err, ShouldBeNil)
			err = scheduleExportTasks(ctx, "foo")
			So(err, ShouldBeNil)
			expected := []*taskspb.CreateExportTask{
				{
					TableName: "foo",
					Start:     timestamppb.New(start),
					Duration:  durationpb.New(ExportDuration),
				},
				{
					TableName: "foo",
					Start:     timestamppb.New(start.Add(1 * ExportDuration)),
					Duration:  durationpb.New(ExportDuration),
				},
				{
					TableName: "foo",
					Start:     timestamppb.New(start.Add(2 * ExportDuration)),
					Duration:  durationpb.New(ExportDuration),
				},
				{
					TableName: "foo",
					Start:     timestamppb.New(start.Add(3 * ExportDuration)),
					Duration:  durationpb.New(ExportDuration),
				},
			}
			So(skdr.Tasks(), ShouldHaveLength, len(expected))
			for i, tsk := range skdr.Tasks() {
				idx := len(expected) - i - 1
				payload := tsk.Payload.(*taskspb.CreateExportTask)
				So(payload, ShouldResembleProto, expected[idx])
			}
			err = datastore.Get(ctx, &state)
			So(err, ShouldBeNil)
			So(state.NextExport, ShouldEqual, start.Add(4*ExportDuration))
		})
		Convey("Creates 0 export tasks if no ExportSchedule object is created", func() {
			ctx, tc, skdr := setup()
			err := scheduleExportTasks(ctx, "foo")
			So(err, ShouldBeNil)
			So(skdr.Tasks(), ShouldBeEmpty)
			state := ExportSchedule{Key: exportScheduleKey(ctx, "foo")}
			err = datastore.Get(ctx, &state)
			So(err, ShouldBeNil)
			So(state.NextExport, ShouldEqual, tc.Now().Add(-MinAge).Truncate(time.Minute))
		})
	})
}
