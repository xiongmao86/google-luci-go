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

package cancel

import (
	"context"
	"testing"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/gae/filter/txndefer"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/tq"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/buildbucket/appengine/model"
	taskdefs "go.chromium.org/luci/buildbucket/appengine/tasks/defs"
	pb "go.chromium.org/luci/buildbucket/proto"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestCancelBuild(t *testing.T) {
	t.Parallel()

	ctx := txndefer.FilterRDS(memory.Use(context.Background()))
	datastore.GetTestable(ctx).AutoIndex(true)
	datastore.GetTestable(ctx).Consistent(true)
	now := testclock.TestRecentTimeLocal
	ctx, _ = testclock.UseTime(ctx, now)

	Convey("CancelBuild", t, func() {
		So(datastore.Put(ctx, &model.Bucket{
			ID:     "bucket",
			Parent: model.ProjectKey(ctx, "project"),
			Proto: &pb.Bucket{
				Acls: []*pb.Acl{
					{
						Identity: "user:user",
						Role:     pb.Acl_SCHEDULER,
					},
				},
			},
		}), ShouldBeNil)
		So(datastore.Put(ctx, &model.Build{
			ID: 1,
			Proto: &pb.Build{
				Id: 1,
				Builder: &pb.BuilderID{
					Project: "project",
					Bucket:  "bucket",
					Builder: "builder",
				},
			},
		}), ShouldBeNil)

		Convey("no children", func() {
			ctx, sch := tq.TestingContext(ctx, nil)
			bld, err := Do(ctx, 1, model.DefaultBuildMask, "")
			So(err, ShouldBeNil)
			So(bld, ShouldResembleProto, &pb.Build{
				Id: 1,
				Builder: &pb.BuilderID{
					Project: "project",
					Bucket:  "bucket",
					Builder: "builder",
				},
				UpdateTime: timestamppb.New(now),
				EndTime:    timestamppb.New(now),
				Input:      &pb.Build_Input{},
				Status:     pb.Status_CANCELED,
			})
			So(sch.Tasks(), ShouldHaveLength, 2)
		})

		Convey("children can outlive parent", func() {
			ctx, sch := tq.TestingContext(ctx, nil)
			So(datastore.Put(ctx, &model.Build{
				ID: 2,
				Proto: &pb.Build{
					Id: 2,
					Builder: &pb.BuilderID{
						Project: "project",
						Bucket:  "bucket",
						Builder: "builder",
					},
					AncestorIds:      []int64{1},
					CanOutliveParent: true,
				},
			}), ShouldBeNil)

			bld, err := Do(ctx, 1, model.DefaultBuildMask, "")
			So(err, ShouldBeNil)
			So(bld, ShouldResembleProto, &pb.Build{
				Id: 1,
				Builder: &pb.BuilderID{
					Project: "project",
					Bucket:  "bucket",
					Builder: "builder",
				},
				UpdateTime: timestamppb.New(now),
				EndTime:    timestamppb.New(now),
				Input:      &pb.Build_Input{},
				Status:     pb.Status_CANCELED,
			})
			So(sch.Tasks().Payloads(), ShouldHaveLength, 2)
		})

		Convey("children cannot outlive parent", func() {
			ctx, sch := tq.TestingContext(ctx, nil)
			So(datastore.Put(ctx, &model.Build{
				ID: 2,
				Proto: &pb.Build{
					Id: 2,
					Builder: &pb.BuilderID{
						Project: "project",
						Bucket:  "bucket",
						Builder: "builder",
					},
					AncestorIds:      []int64{1},
					CanOutliveParent: false,
				},
			}), ShouldBeNil)

			bld, err := Do(ctx, 1, model.DefaultBuildMask, "")
			So(err, ShouldBeNil)
			So(bld, ShouldResembleProto, &pb.Build{
				Id: 1,
				Builder: &pb.BuilderID{
					Project: "project",
					Bucket:  "bucket",
					Builder: "builder",
				},
				UpdateTime: timestamppb.New(now),
				EndTime:    timestamppb.New(now),
				Input:      &pb.Build_Input{},
				Status:     pb.Status_CANCELED,
			})

			// Task of canceling child build is enqueued.
			for _, p := range sch.Tasks().Payloads() {
				switch p.(type) {
				case *taskdefs.CancelBuildTask:
					t := p.(*taskdefs.CancelBuildTask)
					So(t.BuildId, ShouldEqual, 2)
				}
			}
			So(sch.Tasks().Payloads(), ShouldHaveLength, 3)
		})
	})
}
