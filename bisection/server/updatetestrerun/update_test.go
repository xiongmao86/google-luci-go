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

package updatetestrerun

import (
	"context"
	"testing"
	"time"

	. "github.com/smartystreets/goconvey/convey"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/bisection/model"
	"go.chromium.org/luci/bisection/util/testutil"

	pb "go.chromium.org/luci/bisection/proto/v1"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
)

func TestUpdate(t *testing.T) {
	t.Parallel()
	ctx := memory.Use(context.Background())
	testutil.UpdateIndices(ctx)

	cl := testclock.New(testclock.TestTimeUTC)
	cl.Set(time.Unix(10000, 0).UTC())
	ctx = clock.Set(ctx, cl)

	Convey("Invalid request", t, func() {
		req := &pb.UpdateTestAnalysisProgressRequest{}
		err := Update(ctx, req)
		So(err, ShouldNotBeNil)
		So(status.Convert(err).Code(), ShouldEqual, codes.InvalidArgument)

		req.Bbid = 888
		err = Update(ctx, req)
		So(err, ShouldNotBeNil)
		So(status.Convert(err).Code(), ShouldEqual, codes.InvalidArgument)

		req.Bbid = 0
		req.BotId = ""
		err = Update(ctx, req)
		So(err, ShouldNotBeNil)
		So(status.Convert(err).Code(), ShouldEqual, codes.InvalidArgument)
	})

	Convey("Update", t, func() {
		req := &pb.UpdateTestAnalysisProgressRequest{
			Bbid:  800,
			BotId: "bot",
		}
		Convey("No rerun", func() {
			err := Update(ctx, req)
			So(err, ShouldNotBeNil)
			So(status.Convert(err).Code(), ShouldEqual, codes.NotFound)
		})

		rerun := testutil.CreateTestSingleRerun(ctx, &testutil.TestSingleRerunCreationOption{
			ID:     800,
			Status: pb.RerunStatus_RERUN_STATUS_FAILED,
		})
		Convey("Rerun ended", func() {
			err := Update(ctx, req)
			So(err, ShouldNotBeNil)
			So(status.Convert(err).Code(), ShouldEqual, codes.Internal)
			So(err.Error(), ShouldContainSubstring, "rerun has ended")
		})

		rerun.Status = pb.RerunStatus_RERUN_STATUS_IN_PROGRESS
		rerun.AnalysisKey = datastore.MakeKey(ctx, "TestFailureAnalysis", 1)
		So(datastore.Put(ctx, rerun), ShouldBeNil)
		datastore.GetTestable(ctx).CatchupIndexes()

		Convey("No analysis", func() {
			err := Update(ctx, req)
			So(err, ShouldNotBeNil)
			So(status.Convert(err).Code(), ShouldEqual, codes.Internal)
			So(err.Error(), ShouldContainSubstring, "get test failure analysis")
		})

		tfa := testutil.CreateTestFailureAnalysis(ctx, &testutil.TestFailureAnalysisCreationOption{
			ID: 100,
		})
		rerun.AnalysisKey = datastore.KeyForObj(ctx, tfa)
		So(datastore.Put(ctx, rerun), ShouldBeNil)
		datastore.GetTestable(ctx).CatchupIndexes()

		Convey("Invalid rerun type", func() {
			err := Update(ctx, req)
			So(err, ShouldNotBeNil)
			So(status.Convert(err).Code(), ShouldEqual, codes.Internal)
			So(err.Error(), ShouldContainSubstring, "invalid rerun type")
		})

		rerun.Type = model.RerunBuildType_NthSection
		So(datastore.Put(ctx, rerun), ShouldBeNil)
		datastore.GetTestable(ctx).CatchupIndexes()
		Convey("Tests did not run", func() {
			err := Update(ctx, req)
			So(err, ShouldBeNil)
			datastore.GetTestable(ctx).CatchupIndexes()
			err = datastore.Get(ctx, rerun)
			So(err, ShouldBeNil)
			So(rerun.ReportTime, ShouldEqual, time.Unix(10000, 0).UTC())
			So(rerun.Status, ShouldEqual, pb.RerunStatus_RERUN_STATUS_INFRA_FAILED)
		})

	})
}
