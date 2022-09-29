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

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/tsmon"
	"go.chromium.org/luci/common/tsmon/distribution"

	"go.chromium.org/luci/buildbucket/appengine/model"
	pb "go.chromium.org/luci/buildbucket/proto"

	. "github.com/smartystreets/goconvey/convey"
)

func TestTestEvents(t *testing.T) {
	t.Parallel()

	Convey("Works", t, func() {
		ctx, _ := tsmon.WithDummyInMemory(context.Background())
		ctx = WithServiceInfo(ctx, "svc", "job", "ins")
		ctx = WithBuilder(ctx, "project", "bucket", "builder")
		store := tsmon.Store(ctx)

		b := &model.Build{
			ID: 1,
			Proto: &pb.Build{
				Id: 1,
				Builder: &pb.BuilderID{
					Project: "project",
					Bucket:  "bucket",
					Builder: "builder",
				},
				Canary: true,
				Infra: &pb.BuildInfra{
					Backend: &pb.BuildInfra_Backend{
						Task: &pb.Task{},
					},
				},
			},
			CreateTime: testclock.TestRecentTimeUTC,
		}

		Convey("taskStarted", func() {
			Convey("task/started", func() {
				// canary
				b.Proto.Canary = true
				TaskStarted(ctx, b)
				So(store.Get(ctx, V2.TaskCountStarted, time.Time{}, fv("None")), ShouldEqual, 1)

				// experiments
				b.Experiments = []string{"+exp1"}
				TaskStarted(ctx, b)
				So(store.Get(ctx, V2.TaskCountStarted, time.Time{}, fv("exp1")), ShouldEqual, 1)
			})
			Convey("task/scheduling_durations", func() {
				b.Proto.Infra.Backend.Task.StartTime = pbTS(b.CreateTime.Add(33 * time.Second))
				TaskStarted(ctx, b)
				val := store.Get(ctx, V2.TaskDurationScheduling, time.Time{}, fv("None"))
				So(val.(*distribution.Distribution).Sum(), ShouldEqual, 33)

				// experiments
				b.Experiments = []string{"+exp1"}
				TaskStarted(ctx, b)
				val = store.Get(ctx, V2.TaskDurationScheduling, time.Time{}, fv("exp1"))
				So(val.(*distribution.Distribution).Sum(), ShouldEqual, 33)
			})
		})

		Convey("TaskCompleted", func() {
			Convey("tasks/completed", func() {
				b.Proto.Infra.Backend.Task.Status = pb.Status_FAILURE
				TaskCompleted(ctx, b)
				v2fs := fv("FAILURE", "None")
				So(store.Get(ctx, V2.TaskCountCompleted, time.Time{}, v2fs), ShouldEqual, 1)

				b.Proto.Infra.Backend.Task.Status = pb.Status_CANCELED
				TaskCompleted(ctx, b)
				v2fs[0] = "CANCELED"
				So(store.Get(ctx, V2.TaskCountCompleted, time.Time{}, v2fs), ShouldEqual, 1)

				b.Proto.Infra.Backend.Task.Status = pb.Status_INFRA_FAILURE
				TaskCompleted(ctx, b)
				v2fs[0] = "INFRA_FAILURE"
				So(store.Get(ctx, V2.TaskCountCompleted, time.Time{}, v2fs), ShouldEqual, 1)

				// timeout
				b.Proto.Infra.Backend.Task.Status = pb.Status_INFRA_FAILURE
				b.Proto.Infra.Backend.Task.StatusDetails = &pb.StatusDetails{Timeout: &pb.StatusDetails_Timeout{}}
				TaskCompleted(ctx, b)
				v2fs = fv("INFRA_FAILURE", "None")
				So(store.Get(ctx, V2.TaskCountCompleted, time.Time{}, v2fs), ShouldEqual, 2)

				// experiments
				b.Proto.Infra.Backend.Task.Status = pb.Status_SUCCESS
				b.Experiments = []string{"+exp1", "+exp2"}
				v2fs = fv("SUCCESS", "exp1|exp2")
				TaskCompleted(ctx, b)
				So(store.Get(ctx, V2.TaskCountCompleted, time.Time{}, v2fs), ShouldEqual, 1)
			})

			b.Proto.Infra.Backend.Task.Status = pb.Status_SUCCESS
			v2fs := fv("SUCCESS", "None")

			Convey("tasks/cycle_durations", func() {
				b.Proto.Infra.Backend.Task.EndTime = pbTS(b.CreateTime.Add(33 * time.Second))
				TaskCompleted(ctx, b)
				val := store.Get(ctx, V2.TaskDurationCycle, time.Time{}, v2fs)
				So(val.(*distribution.Distribution).Sum(), ShouldEqual, 33)

				// experiments
				b.Experiments = []string{"+exp2", "+exp1"}
				TaskCompleted(ctx, b)
				val = store.Get(ctx, V2.TaskDurationCycle, time.Time{}, fv("SUCCESS", "exp1|exp2"))
				So(val.(*distribution.Distribution).Sum(), ShouldEqual, 33)
			})

			Convey("tasks/run_durations", func() {
				b.Proto.Infra.Backend.Task.StartTime = pbTS(b.CreateTime.Add(3 * time.Second))
				b.Proto.Infra.Backend.Task.EndTime = pbTS(b.CreateTime.Add(33 * time.Second))

				TaskCompleted(ctx, b)
				val := store.Get(ctx, V2.TaskDurationRun, time.Time{}, v2fs)
				So(val.(*distribution.Distribution).Sum(), ShouldEqual, 30)

				// experiments
				b.Experiments = []string{"+exp2", "+exp1"}
				TaskCompleted(ctx, b)
				val = store.Get(ctx, V2.TaskDurationRun, time.Time{}, fv("SUCCESS", "exp1|exp2"))
				So(val.(*distribution.Distribution).Sum(), ShouldEqual, 30)
			})
		})
	})
}
