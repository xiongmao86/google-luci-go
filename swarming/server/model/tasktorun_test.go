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

package model

import (
	"context"
	"testing"

	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"

	. "github.com/smartystreets/goconvey/convey"
	// . "go.chromium.org/luci/common/testing/assertions"
)

func TestTaskToRuns(t *testing.T) {
	t.Parallel()

	Convey("TestTaskToRuns", t, func() {
		ctx := memory.Use(context.Background())

		taskSliceAndToRun := func(val string, taskReq *datastore.Key) (TaskSlice, *TaskToRun) {
			dim := TaskDimensions{
				"d1": {"v1", "v2"},
				"d2": {val},
			}
			taskSlice := TaskSlice{
				Properties: TaskProperties{
					Dimensions: dim,
				},
			}

			shardIdx := sliceToToRunShardIndex(taskSlice)
			toRun := &TaskToRun{
				Key:        TaskToRunKey(ctx, taskReq, shardIdx, 1),
				Dimensions: dim,
			}
			return taskSlice, toRun
		}

		key, err := TaskIDToRequestKey(ctx, "65aba3a3e6b99310")
		So(err, ShouldBeNil)

		taskSlice1, toRun1 := taskSliceAndToRun("v3", key)
		taskSlice2, toRun2 := taskSliceAndToRun("v4", key)
		taskSlice3, toRun3 := taskSliceAndToRun("v5", key)

		taskReq := &TaskRequest{
			Key:        key,
			TaskSlices: []TaskSlice{taskSlice1, taskSlice2, taskSlice3},
		}

		So(datastore.Put(ctx, taskReq, toRun1, toRun2, toRun3), ShouldBeNil)

		Convey("GetTaskToRuns", func() {
			Convey("get the first one", func() {
				toRuns, err := GetTaskToRuns(ctx, taskReq, 0)
				So(err, ShouldBeNil)
				So(len(toRuns), ShouldEqual, 1)
				So(toRuns[0].Dimensions["d2"], ShouldResemble, []string{"v3"})
			})

			Convey("get all", func() {
				toRuns, err := GetTaskToRuns(ctx, taskReq, len(taskReq.TaskSlices))
				So(err, ShouldBeNil)
				So(len(toRuns), ShouldEqual, 3)
			})

			Convey("get some", func() {
				toRuns, err := GetTaskToRuns(ctx, taskReq, 1)
				So(err, ShouldBeNil)
				So(len(toRuns), ShouldEqual, 2)
			})
		})

		Convey("Consume", func() {
			claimID := "claim_id"
			toRun1.Consume(claimID)
			So(toRun1.ClaimID.Get(), ShouldEqual, claimID)
			So(toRun1.Expiration.Get().IsZero(), ShouldBeTrue)
			So(toRun1.QueueNumber.Get(), ShouldEqual, 0)
		})
	})
}
