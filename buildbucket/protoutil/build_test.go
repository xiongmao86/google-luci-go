// Copyright 2019 The LUCI Authors.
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

package protoutil

import (
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	pb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/clock/testclock"
	. "go.chromium.org/luci/common/testing/assertions"

	. "github.com/smartystreets/goconvey/convey"
)

func TestTimestamps(t *testing.T) {
	t.Parallel()

	Convey("Durations", t, func() {
		build := &pb.Build{
			CreateTime: &timestamppb.Timestamp{Seconds: 1000},
			StartTime:  &timestamppb.Timestamp{Seconds: 1010},
			EndTime:    &timestamppb.Timestamp{Seconds: 1030},
		}
		dur, ok := SchedulingDuration(build)
		So(ok, ShouldBeTrue)
		So(dur, ShouldEqual, 10*time.Second)

		dur, ok = RunDuration(build)
		So(ok, ShouldBeTrue)
		So(dur, ShouldEqual, 20*time.Second)
	})
}

func TestSetStatus(t *testing.T) {
	t.Parallel()

	Convey("SetStatus", t, func() {
		build := &pb.Build{}
		now := testclock.TestRecentTimeUTC

		Convey("STARTED", func() {
			SetStatus(now, build, pb.Status_STARTED)
			So(build, ShouldResembleProto, &pb.Build{
				Status:     pb.Status_STARTED,
				StartTime:  timestamppb.New(now),
				UpdateTime: timestamppb.New(now),
			})

			Convey("no-op", func() {
				SetStatus(now.Add(time.Minute), build, pb.Status_STARTED)
				So(build, ShouldResembleProto, &pb.Build{
					Status:     pb.Status_STARTED,
					StartTime:  timestamppb.New(now),
					UpdateTime: timestamppb.New(now),
				})
			})
		})

		Convey("CANCELED", func() {
			SetStatus(now, build, pb.Status_CANCELED)
			So(build, ShouldResembleProto, &pb.Build{
				Status:     pb.Status_CANCELED,
				UpdateTime: timestamppb.New(now),
				EndTime:    timestamppb.New(now),
			})
		})
	})
}

func TestSetEndedStatus(t *testing.T) {
	t.Parallel()

	Convey("SetEndedStatus", t, func() {
		build := &pb.Build{}
		now := testclock.TestRecentTimeUTC

		Convey("non ended", func() {
			SetEndedStatus(now, build, pb.Status_STARTED, time.Time{})
			So(build, ShouldResembleProto, &pb.Build{})

			Convey("same status", func() {
				build.Status = pb.Status_SUCCESS
				SetEndedStatus(now, build,  pb.Status_SUCCESS, time.Time{})
				So(build, ShouldResembleProto, &pb.Build{
					Status:     pb.Status_SUCCESS,
				})
			})
		})

		Convey("change status and correct start time", func() {
			SetEndedStatus(now, build, pb.Status_INFRA_FAILURE, now.Add(-time.Minute))
			So(build, ShouldResembleProto, &pb.Build{
				Status:     pb.Status_INFRA_FAILURE,
				StartTime: timestamppb.New(now.Add(-time.Minute)),
				UpdateTime: timestamppb.New(now),
				EndTime:    timestamppb.New(now),
			})
		})


		Convey("change status and not correct start time", func() {
			build.StartTime = timestamppb.New(now)
			SetEndedStatus(now, build, pb.Status_INFRA_FAILURE, now.Add(-time.Minute))
			So(build, ShouldResembleProto, &pb.Build{
				Status:     pb.Status_INFRA_FAILURE,
				StartTime: timestamppb.New(now),
				UpdateTime: timestamppb.New(now),
				EndTime:    timestamppb.New(now),
			})
		})
	})
}