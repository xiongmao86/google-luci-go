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

package model

import (
	"context"
	"testing"

	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"

	pb "go.chromium.org/luci/buildbucket/proto"

	. "github.com/smartystreets/goconvey/convey"
)

func TestTask(t *testing.T) {
	t.Parallel()
	Convey("Task", t, func() {
		ctx := memory.Use(context.Background())

		datastore.GetTestable(ctx).AutoIndex(true)
		datastore.GetTestable(ctx).Consistent(true)

		Convey("read/write", func() {
			b := &Build{
				ID: 1,
				Proto: &pb.Build{
					Id: 1,
				},
			}
			key := datastore.KeyForObj(ctx, b)
			task := &Task{
				TaskId: TaskID{
					ID: "1",
				},
				Build: key,
				Proto: &pb.Task{
					Id: &pb.TaskID{
						Target: "",
						Id:     "1",
					},
				},
			}
			So(datastore.Put(ctx, task), ShouldBeNil)
		})
	})
}
