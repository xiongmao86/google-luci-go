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
	. "go.chromium.org/luci/common/testing/assertions"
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
		tfa := testutil.CreateTestFailureAnalysis(ctx, &testutil.TestFailureAnalysisCreationOption{
			ID: 100,
		})

		Convey("No rerun", func() {
			req := &pb.UpdateTestAnalysisProgressRequest{
				Bbid:  800,
				BotId: "bot",
			}
			err := Update(ctx, req)
			So(err, ShouldNotBeNil)
			So(status.Convert(err).Code(), ShouldEqual, codes.NotFound)
		})

		Convey("Rerun ended", func() {
			req := &pb.UpdateTestAnalysisProgressRequest{
				Bbid:  801,
				BotId: "bot",
			}
			testutil.CreateTestSingleRerun(ctx, &testutil.TestSingleRerunCreationOption{
				ID:     801,
				Status: pb.RerunStatus_RERUN_STATUS_FAILED,
			})
			err := Update(ctx, req)
			So(err, ShouldNotBeNil)
			So(status.Convert(err).Code(), ShouldEqual, codes.Internal)
			So(err.Error(), ShouldContainSubstring, "rerun has ended")
		})

		Convey("No analysis", func() {
			req := &pb.UpdateTestAnalysisProgressRequest{
				Bbid:  802,
				BotId: "bot",
			}
			testutil.CreateTestSingleRerun(ctx, &testutil.TestSingleRerunCreationOption{
				ID:          802,
				Status:      pb.RerunStatus_RERUN_STATUS_IN_PROGRESS,
				AnalysisKey: datastore.MakeKey(ctx, "TestFailureAnalysis", 1),
			})

			err := Update(ctx, req)
			So(err, ShouldNotBeNil)
			So(status.Convert(err).Code(), ShouldEqual, codes.Internal)
			So(err.Error(), ShouldContainSubstring, "get test failure analysis")
		})

		Convey("Invalid rerun type", func() {
			req := &pb.UpdateTestAnalysisProgressRequest{
				Bbid:  803,
				BotId: "bot",
			}
			testutil.CreateTestSingleRerun(ctx, &testutil.TestSingleRerunCreationOption{
				ID:          803,
				Status:      pb.RerunStatus_RERUN_STATUS_IN_PROGRESS,
				AnalysisKey: datastore.KeyForObj(ctx, tfa),
			})

			err := Update(ctx, req)
			So(err, ShouldNotBeNil)
			So(status.Convert(err).Code(), ShouldEqual, codes.Internal)
			So(err.Error(), ShouldContainSubstring, "invalid rerun type")
		})

		Convey("Tests did not run", func() {
			req := &pb.UpdateTestAnalysisProgressRequest{
				Bbid:  804,
				BotId: "bot",
			}
			rerun := testutil.CreateTestSingleRerun(ctx, &testutil.TestSingleRerunCreationOption{
				ID:          804,
				Status:      pb.RerunStatus_RERUN_STATUS_IN_PROGRESS,
				AnalysisKey: datastore.KeyForObj(ctx, tfa),
				Type:        model.RerunBuildType_NthSection,
			})

			err := Update(ctx, req)
			So(err, ShouldBeNil)
			datastore.GetTestable(ctx).CatchupIndexes()
			err = datastore.Get(ctx, rerun)
			So(err, ShouldBeNil)
			So(rerun.ReportTime, ShouldEqual, time.Unix(10000, 0).UTC())
			So(rerun.Status, ShouldEqual, pb.RerunStatus_RERUN_STATUS_INFRA_FAILED)
		})

		Convey("No test bundle", func() {
			req := &pb.UpdateTestAnalysisProgressRequest{
				Bbid:         805,
				BotId:        "bot",
				RunSucceeded: true,
			}
			rerun := testutil.CreateTestSingleRerun(ctx, &testutil.TestSingleRerunCreationOption{
				ID:          805,
				Status:      pb.RerunStatus_RERUN_STATUS_IN_PROGRESS,
				AnalysisKey: datastore.KeyForObj(ctx, tfa),
				Type:        model.RerunBuildType_NthSection,
			})
			err := Update(ctx, req)
			So(err, ShouldNotBeNil)
			So(status.Convert(err).Code(), ShouldEqual, codes.Internal)
			So(err.Error(), ShouldContainSubstring, "get test failure bundle")

			datastore.GetTestable(ctx).CatchupIndexes()
			err = datastore.Get(ctx, rerun)
			So(err, ShouldBeNil)
			So(rerun.ReportTime, ShouldEqual, time.Unix(10000, 0).UTC())
			So(rerun.Status, ShouldEqual, pb.RerunStatus_RERUN_STATUS_INFRA_FAILED)
		})

		Convey("No result for primary failure", func() {
			tfa := testutil.CreateTestFailureAnalysis(ctx, &testutil.TestFailureAnalysisCreationOption{
				ID: 106,
			})

			req := &pb.UpdateTestAnalysisProgressRequest{
				Bbid:         806,
				BotId:        "bot",
				RunSucceeded: true,
			}
			rerun := testutil.CreateTestSingleRerun(ctx, &testutil.TestSingleRerunCreationOption{
				ID:          806,
				Status:      pb.RerunStatus_RERUN_STATUS_IN_PROGRESS,
				AnalysisKey: datastore.KeyForObj(ctx, tfa),
				Type:        model.RerunBuildType_NthSection,
			})

			// Set up test failures
			testutil.CreateTestFailure(ctx, &testutil.TestFailureCreationOption{
				ID:          1061,
				IsPrimary:   true,
				TestID:      "test1",
				VariantHash: "hash1",
				Analysis:    tfa,
			})
			testutil.CreateTestFailure(ctx, &testutil.TestFailureCreationOption{
				ID:          1062,
				TestID:      "test2",
				VariantHash: "hash2",
				Analysis:    tfa,
			})

			err := Update(ctx, req)
			So(err, ShouldNotBeNil)
			So(status.Convert(err).Code(), ShouldEqual, codes.Internal)
			So(err.Error(), ShouldContainSubstring, "no result for primary failure")
			datastore.GetTestable(ctx).CatchupIndexes()
			err = datastore.Get(ctx, rerun)
			So(err, ShouldBeNil)
			So(rerun.ReportTime, ShouldEqual, time.Unix(10000, 0).UTC())
			So(rerun.Status, ShouldEqual, pb.RerunStatus_RERUN_STATUS_INFRA_FAILED)
		})

		Convey("Primary test failure skipped", func() {
			tfa := testutil.CreateTestFailureAnalysis(ctx, &testutil.TestFailureAnalysisCreationOption{
				ID: 107,
			})

			req := &pb.UpdateTestAnalysisProgressRequest{
				Bbid:         807,
				BotId:        "bot",
				RunSucceeded: true,
				Results: []*pb.TestResult{
					{
						TestId:      "test1",
						VariantHash: "hash1",
						IsExpected:  true,
						Status:      pb.TestResultStatus_SKIP,
					},
					{
						TestId:      "test2",
						VariantHash: "hash2",
						IsExpected:  true,
						Status:      pb.TestResultStatus_PASS,
					},
				},
			}

			// Set up test failures
			tf1 := testutil.CreateTestFailure(ctx, &testutil.TestFailureCreationOption{
				ID:          1071,
				IsPrimary:   true,
				TestID:      "test1",
				VariantHash: "hash1",
				Analysis:    tfa,
			})
			tf2 := testutil.CreateTestFailure(ctx, &testutil.TestFailureCreationOption{
				ID:          1072,
				TestID:      "test2",
				VariantHash: "hash2",
				Analysis:    tfa,
			})
			rerun := testutil.CreateTestSingleRerun(ctx, &testutil.TestSingleRerunCreationOption{
				ID:          807,
				Status:      pb.RerunStatus_RERUN_STATUS_IN_PROGRESS,
				AnalysisKey: datastore.KeyForObj(ctx, tfa),
				Type:        model.RerunBuildType_NthSection,
				TestResult: model.RerunTestResults{
					Results: []model.RerunSingleTestResult{
						{
							TestFailureKey: datastore.KeyForObj(ctx, tf1),
						},
						{
							TestFailureKey: datastore.KeyForObj(ctx, tf2),
						},
					},
				},
			})
			err := Update(ctx, req)
			So(err, ShouldBeNil)
			datastore.GetTestable(ctx).CatchupIndexes()
			err = datastore.Get(ctx, rerun)
			So(err, ShouldBeNil)
			So(rerun.ReportTime, ShouldEqual, time.Unix(10000, 0).UTC())
			So(rerun.Status, ShouldEqual, pb.RerunStatus_RERUN_STATUS_TEST_SKIPPED)
			So(rerun.TestResults, ShouldResembleProto, model.RerunTestResults{
				IsFinalized: true,
				Results: []model.RerunSingleTestResult{
					{
						TestFailureKey: datastore.KeyForObj(ctx, tf1),
					},
					{
						TestFailureKey: datastore.KeyForObj(ctx, tf2),
						ExpectedCount:  1,
					},
				},
			})
			err = datastore.Get(ctx, tf2)
			So(err, ShouldBeNil)
			So(tf2.IsDiverged, ShouldBeFalse)
		})

		Convey("Primary test failure expected", func() {
			tfa := testutil.CreateTestFailureAnalysis(ctx, &testutil.TestFailureAnalysisCreationOption{
				ID: 108,
			})

			req := &pb.UpdateTestAnalysisProgressRequest{
				Bbid:         808,
				BotId:        "bot",
				RunSucceeded: true,
				Results: []*pb.TestResult{
					{
						TestId:      "test1",
						VariantHash: "hash1",
						IsExpected:  true,
						Status:      pb.TestResultStatus_PASS,
					},
					{
						TestId:      "test2",
						VariantHash: "hash2",
						IsExpected:  true,
						Status:      pb.TestResultStatus_PASS,
					},
					{
						TestId:      "test3",
						VariantHash: "hash3",
						IsExpected:  false,
						Status:      pb.TestResultStatus_FAIL,
					},
					{
						TestId:      "test4",
						VariantHash: "hash4",
						IsExpected:  false,
						Status:      pb.TestResultStatus_SKIP,
					},
				},
			}

			// Set up test failures
			tf1 := testutil.CreateTestFailure(ctx, &testutil.TestFailureCreationOption{
				ID:          1081,
				IsPrimary:   true,
				TestID:      "test1",
				VariantHash: "hash1",
				Analysis:    tfa,
			})
			tf2 := testutil.CreateTestFailure(ctx, &testutil.TestFailureCreationOption{
				ID:          1082,
				TestID:      "test2",
				VariantHash: "hash2",
				Analysis:    tfa,
			})
			tf3 := testutil.CreateTestFailure(ctx, &testutil.TestFailureCreationOption{
				ID:          1083,
				TestID:      "test3",
				VariantHash: "hash3",
				Analysis:    tfa,
			})
			tf4 := testutil.CreateTestFailure(ctx, &testutil.TestFailureCreationOption{
				ID:          1084,
				TestID:      "test4",
				VariantHash: "hash4",
				Analysis:    tfa,
			})

			rerun := testutil.CreateTestSingleRerun(ctx, &testutil.TestSingleRerunCreationOption{
				ID:          808,
				Status:      pb.RerunStatus_RERUN_STATUS_IN_PROGRESS,
				AnalysisKey: datastore.KeyForObj(ctx, tfa),
				Type:        model.RerunBuildType_NthSection,
				TestResult: model.RerunTestResults{
					Results: []model.RerunSingleTestResult{
						{
							TestFailureKey: datastore.KeyForObj(ctx, tf1),
						},
						{
							TestFailureKey: datastore.KeyForObj(ctx, tf2),
						},
						{
							TestFailureKey: datastore.KeyForObj(ctx, tf3),
						},
						{
							TestFailureKey: datastore.KeyForObj(ctx, tf4),
						},
					},
				},
			})
			err := Update(ctx, req)
			So(err, ShouldBeNil)
			datastore.GetTestable(ctx).CatchupIndexes()
			err = datastore.Get(ctx, rerun)
			So(err, ShouldBeNil)
			So(rerun.ReportTime, ShouldEqual, time.Unix(10000, 0).UTC())
			So(rerun.Status, ShouldEqual, pb.RerunStatus_RERUN_STATUS_PASSED)
			So(rerun.TestResults, ShouldResembleProto, model.RerunTestResults{
				IsFinalized: true,
				Results: []model.RerunSingleTestResult{
					{
						TestFailureKey: datastore.KeyForObj(ctx, tf1),
						ExpectedCount:  1,
					},
					{
						TestFailureKey: datastore.KeyForObj(ctx, tf2),
						ExpectedCount:  1,
					},
					{
						TestFailureKey:  datastore.KeyForObj(ctx, tf3),
						UnexpectedCount: 1,
					},
					{
						TestFailureKey: datastore.KeyForObj(ctx, tf4),
					},
				},
			})
			err = datastore.Get(ctx, tf2)
			So(err, ShouldBeNil)
			So(tf2.IsDiverged, ShouldBeFalse)
			err = datastore.Get(ctx, tf3)
			So(err, ShouldBeNil)
			So(tf3.IsDiverged, ShouldBeTrue)
			err = datastore.Get(ctx, tf4)
			So(err, ShouldBeNil)
			So(tf4.IsDiverged, ShouldBeTrue)
		})

		Convey("Primary test failure unexpected", func() {
			tfa := testutil.CreateTestFailureAnalysis(ctx, &testutil.TestFailureAnalysisCreationOption{
				ID: 109,
			})

			req := &pb.UpdateTestAnalysisProgressRequest{
				Bbid:         809,
				BotId:        "bot",
				RunSucceeded: true,
				Results: []*pb.TestResult{
					{
						TestId:      "test1",
						VariantHash: "hash1",
						IsExpected:  false,
						Status:      pb.TestResultStatus_FAIL,
					},
					{
						TestId:      "test2",
						VariantHash: "hash2",
						IsExpected:  true,
						Status:      pb.TestResultStatus_PASS,
					},
					{
						TestId:      "test3",
						VariantHash: "hash3",
						IsExpected:  false,
						Status:      pb.TestResultStatus_FAIL,
					},
					{
						TestId:      "test4",
						VariantHash: "hash4",
						IsExpected:  false,
						Status:      pb.TestResultStatus_SKIP,
					},
				},
			}

			// Set up test failures
			tf1 := testutil.CreateTestFailure(ctx, &testutil.TestFailureCreationOption{
				ID:          1091,
				IsPrimary:   true,
				TestID:      "test1",
				VariantHash: "hash1",
				Analysis:    tfa,
			})
			tf2 := testutil.CreateTestFailure(ctx, &testutil.TestFailureCreationOption{
				ID:          1092,
				TestID:      "test2",
				VariantHash: "hash2",
				Analysis:    tfa,
			})
			tf3 := testutil.CreateTestFailure(ctx, &testutil.TestFailureCreationOption{
				ID:          1093,
				TestID:      "test3",
				VariantHash: "hash3",
				Analysis:    tfa,
			})
			tf4 := testutil.CreateTestFailure(ctx, &testutil.TestFailureCreationOption{
				ID:          1094,
				TestID:      "test4",
				VariantHash: "hash4",
				Analysis:    tfa,
			})

			rerun := testutil.CreateTestSingleRerun(ctx, &testutil.TestSingleRerunCreationOption{
				ID:          809,
				Status:      pb.RerunStatus_RERUN_STATUS_IN_PROGRESS,
				AnalysisKey: datastore.KeyForObj(ctx, tfa),
				Type:        model.RerunBuildType_NthSection,
				TestResult: model.RerunTestResults{
					Results: []model.RerunSingleTestResult{
						{
							TestFailureKey: datastore.KeyForObj(ctx, tf1),
						},
						{
							TestFailureKey: datastore.KeyForObj(ctx, tf2),
						},
						{
							TestFailureKey: datastore.KeyForObj(ctx, tf3),
						},
						{
							TestFailureKey: datastore.KeyForObj(ctx, tf4),
						},
					},
				},
			})
			err := Update(ctx, req)
			So(err, ShouldBeNil)
			datastore.GetTestable(ctx).CatchupIndexes()
			err = datastore.Get(ctx, rerun)
			So(err, ShouldBeNil)
			So(rerun.ReportTime, ShouldEqual, time.Unix(10000, 0).UTC())
			So(rerun.Status, ShouldEqual, pb.RerunStatus_RERUN_STATUS_FAILED)
			So(rerun.TestResults, ShouldResembleProto, model.RerunTestResults{
				IsFinalized: true,
				Results: []model.RerunSingleTestResult{
					{
						TestFailureKey:  datastore.KeyForObj(ctx, tf1),
						UnexpectedCount: 1,
					},
					{
						TestFailureKey: datastore.KeyForObj(ctx, tf2),
						ExpectedCount:  1,
					},
					{
						TestFailureKey:  datastore.KeyForObj(ctx, tf3),
						UnexpectedCount: 1,
					},
					{
						TestFailureKey: datastore.KeyForObj(ctx, tf4),
					},
				},
			})
			err = datastore.Get(ctx, tf2)
			So(err, ShouldBeNil)
			So(tf2.IsDiverged, ShouldBeTrue)
			err = datastore.Get(ctx, tf3)
			So(err, ShouldBeNil)
			So(tf3.IsDiverged, ShouldBeFalse)
			err = datastore.Get(ctx, tf4)
			So(err, ShouldBeNil)
			So(tf4.IsDiverged, ShouldBeTrue)
		})
	})
}
