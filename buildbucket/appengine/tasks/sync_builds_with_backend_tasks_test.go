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

package tasks

import (
	"context"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/gae/filter/txndefer"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/caching"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/buildbucket/appengine/internal/config"
	"go.chromium.org/luci/buildbucket/appengine/internal/metrics"
	"go.chromium.org/luci/buildbucket/appengine/model"
	pb "go.chromium.org/luci/buildbucket/proto"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestSyncBuildsWithBackendTasks(t *testing.T) {
	ctl := gomock.NewController(t)
	defer ctl.Finish()
	ctx := context.Background()
	mc := NewMockedClient(ctx, ctl)
	now := testclock.TestRecentTimeUTC
	ctx, _ = testclock.UseTime(ctx, now)
	ctx = context.WithValue(ctx, MockTaskBackendClientKey{}, mc)
	ctx = caching.WithEmptyProcessCache(ctx)
	ctx = memory.UseWithAppID(ctx, "dev~app-id")
	ctx = txndefer.FilterRDS(ctx)
	ctx = metrics.WithServiceInfo(ctx, "svc", "job", "ins")
	datastore.GetTestable(ctx).AutoIndex(true)
	datastore.GetTestable(ctx).Consistent(true)

	t.Parallel()
	Convey("SyncBuildsWithBackendTasks", t, func() {
		ctx, sch := tq.TestingContext(ctx, nil)
		backendSetting := []*pb.BackendSetting{
			&pb.BackendSetting{
				Target:   "swarming",
				Hostname: "hostname",
			},
		}
		settingsCfg := &pb.SettingsCfg{Backends: backendSetting}
		err := config.SetTestSettingsCfg(ctx, settingsCfg)
		So(err, ShouldBeNil)

		getEntities := func(bIDs []int64) []*model.Build {
			var blds []*model.Build
			for _, id := range bIDs {
				blds = append(blds, &model.Build{ID: id})
			}
			So(datastore.Get(ctx, blds), ShouldBeNil)
			return blds
		}

		Convey("nothing to update", func() {
			updateTime := now.Add(-2 * time.Minute)
			bIDs := []int64{3, 4, 5}
			prepEntities(ctx, 3, pb.Status_STARTED, "", timestamppb.New(updateTime))
			prepEntities(ctx, 4, pb.Status_FAILURE, "", timestamppb.New(updateTime))
			prepEntities(ctx, 5, pb.Status_SCHEDULED, "no_task", timestamppb.New(updateTime))
			err := SyncBuildsWithBackendTasks(ctx, bIDs, timestamppb.New(now.Add(-10*time.Minute)))
			So(err, ShouldBeNil)
			So(sch.Tasks(), ShouldBeEmpty)
			blds := getEntities(bIDs)
			for _, b := range blds {
				So(b.Proto.UpdateTime.AsTime(), ShouldEqual, updateTime)
			}
		})

		Convey("ok", func() {
			updateTimePb := timestamppb.New(now.Add(-time.Hour))
			bIDs := []int64{1, 2}
			for _, id := range bIDs {
				prepEntities(ctx, id, pb.Status_STARTED, "", updateTimePb)
			}

			err := SyncBuildsWithBackendTasks(ctx, bIDs, timestamppb.New(now.Add(-10*time.Minute)))
			So(err, ShouldBeNil)
			So(sch.Tasks(), ShouldBeEmpty)
			blds := getEntities(bIDs)
			for _, b := range blds {
				So(b.Proto.UpdateTime.AsTime(), ShouldEqual, now)
			}
		})

		Convey("ok end builds", func() {
			updateTimePb := timestamppb.New(now.Add(-time.Hour))
			bIDs := []int64{3, 4}
			for _, id := range bIDs {
				prepEntities(ctx, id, pb.Status_STARTED, "ended", updateTimePb)
			}

			err := SyncBuildsWithBackendTasks(ctx, bIDs, timestamppb.New(now.Add(-10*time.Minute)))
			So(err, ShouldBeNil)
			// TQ tasks for pubsub-notification *2, bq-export, and invocation-finalization per build.
			So(sch.Tasks(), ShouldHaveLength, 8)
			blds := getEntities(bIDs)
			for _, b := range blds {
				So(b.Proto.UpdateTime.AsTime(), ShouldEqual, now)
				So(b.Status, ShouldEqual, pb.Status_SUCCESS)
			}
		})

		Convey("partially ok", func() {
			updateTime := now.Add(-time.Hour)
			updateTimePb := timestamppb.New(updateTime)
			bIDs := []int64{5, 6}
			prepEntities(ctx, 5, pb.Status_STARTED, "", updateTimePb)
			prepEntities(ctx, 6, pb.Status_STARTED, "fail_me", updateTimePb)

			err := SyncBuildsWithBackendTasks(ctx, bIDs, timestamppb.New(now.Add(-10*time.Minute)))
			So(err, ShouldBeNil)
			So(sch.Tasks(), ShouldBeEmpty)
			blds := getEntities(bIDs)
			So(blds[0].Proto.UpdateTime.AsTime(), ShouldEqual, now)
			So(blds[1].Proto.UpdateTime.AsTime(), ShouldEqual, updateTime)
		})

		Convey("all fail", func() {
			updateTime := now.Add(-time.Hour)
			updateTimePb := timestamppb.New(updateTime)
			bIDs := []int64{5, 6}
			prepEntities(ctx, 5, pb.Status_STARTED, "", updateTimePb)
			prepEntities(ctx, 6, pb.Status_STARTED, "all_fail", updateTimePb)

			err := SyncBuildsWithBackendTasks(ctx, bIDs, timestamppb.New(now.Add(-10*time.Minute)))
			So(err, ShouldErrLike, "idk, wanted to fail i guess :/")
			So(sch.Tasks(), ShouldBeEmpty)
			blds := getEntities(bIDs)
			for _, b := range blds {
				So(b.Proto.UpdateTime.AsTime(), ShouldEqual, updateTime)
			}
		})
	})
}
