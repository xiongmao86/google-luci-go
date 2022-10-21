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

package tasks

import (
	"context"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/buildbucket/appengine/model"
	. "go.chromium.org/luci/common/testing/assertions"

	pb "go.chromium.org/luci/buildbucket/proto"
)

func TestBackendTask(t *testing.T) {
	ctx := context.Background()
	build := &model.Build{}
	infra := &model.BuildInfra{}
	task := &pb.Task{}

	Convey("assert SyncBuildWithBackend", t, func() {
		err := SyncBuildWithBackend(ctx, 0, 0)
		So(err, ShouldErrLike, "Method not implemented")
	})

	Convey("assert syncBuildWithBackendTaskResult", t, func() {
		err := syncBuildWithBackendTaskResult(ctx, 0, "0")
		So(err, ShouldErrLike, "Method not implemented")
	})

	Convey("assert updateBuildFromBackendTaskResult", t, func() {
		_, err := updateBuildFromBackendTaskResult(ctx, build, infra, task)
		So(err, ShouldErrLike, "Method not implemented")
	})

	Convey("assert createBackendTask", t, func() {
		err := createBackendTask(ctx, build)
		So(err, ShouldErrLike, "Method not implemented")
	})
}
