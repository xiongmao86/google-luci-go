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

// Package testfailuredetection analyses recent test failures with
// the changepoint analysis from LUCI analysis, and select test failures to bisect.
package testfailuredetection

import (
	"context"
	"testing"
	"time"

	"cloud.google.com/go/bigquery"
	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/bisection/internal/lucianalysis"
	"go.chromium.org/luci/bisection/model"
	tpb "go.chromium.org/luci/bisection/task/proto"
	"go.chromium.org/luci/bisection/testfailurebisection"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/server/tq"
)

func TestRedundancyScore(t *testing.T) {
	t.Parallel()

	Convey("Empty datastore", t, func() {
		ctx := memory.Use(context.Background())
		failure := fakeTestFailure(101, "testID", "testvarianthash")
		failure.RegressionStartPosition = 1
		failure.RegressionEndPosition = 100

		score, err := redundancyScore(ctx, failure)
		So(err, ShouldBeNil)
		So(score, ShouldEqual, 0)
	})
	Convey("Same test variant exist", t, func() {
		Convey("no overlap regression range", func() {
			ctx := memory.Use(context.Background())

			failure := fakeTestFailure(101, "testID", "testvarianthash")
			failure.RegressionStartPosition = 1
			failure.RegressionEndPosition = 100

			score, err := redundancyScore(ctx, failure)
			So(err, ShouldBeNil)
			So(score, ShouldEqual, 0)
		})
		Convey("overlap regression range", func() {

		})
	})
	Convey("Same test exist, same test variant not exist", t, func() {

	})
}

func TestFailureDetection(t *testing.T) {
	t.Parallel()
	testfailurebisection.RegisterTaskClass()
	ctx := memory.Use(context.Background())
	ctx, skdr := tq.TestingContext(ctx, nil)

	Convey("No error - Empty datastore", t, func() {
		analysisClient := &fakeLUCIAnalysisClient{}
		d := TestFailureDetector{Lucianalysis: analysisClient}
		task := &tpb.TestFailureDetectionTask{
			Project:          "testProject",
			VariantPredicate: &tpb.VariantPredicate{},
		}
		analysisClient.testFailuresByProject["testProject"] = []*lucianalysis.BuilderRegressionGroup{
			fakeBuilderRegressionGroup(), fakeBuilderRegressionGroup(),
		}

		err := d.Find(c, task)
		So(err, ShouldBeNil)
		// TestFailure and TestFailureAnalysis is saved.
		datastoreutil.get

		So(len(skdr.Tasks().Payloads()), ShouldEqual, 1)
		resultsTask := skdr.Tasks().Payloads()[0].(*taskspb.JoinBuild)

		expectedTask := &taskspb.JoinBuild{
			Host:    bbHost,
			Project: "buildproject",
			Id:      14141414,
		}
		So(resultsTask, ShouldResembleProto, expectedTask)
	})
}

type fakeLUCIAnalysisClient struct {
	testFailuresByProject map[string][]*lucianalysis.BuilderRegressionGroup
}

func (f *fakeLUCIAnalysisClient) ReadTestFailures(ctx context.Context, opts lucianalysis.ReadTestFailuresOptions) ([]*lucianalysis.BuilderRegressionGroup, error) {
	return f.testFailuresByProject[opts.Project], nil
}

func fakeBuilderRegressionGroup() *lucianalysis.BuilderRegressionGroup {
	return &lucianalysis.BuilderRegressionGroup{
		RefHash: bqString("testRefHash"),
		RegressionStartPosition: bigquery.NullInt64{
			Int64: 1,
			Valid: true,
		},
		RegressionEndPosition: bigquery.NullInt64{
			Int64: 100,
			Valid: true,
		},
		StartPositionFailureRate: 0,
		EndPositionFailureRate:   1,
		TestVariants: []*lucianalysis.TestVariant{
			{
				TestID:      bqString("testID"),
				VariantHash: bqString("testVariantHash"),
				Variant: bigquery.NullJSON{
					JSONVal: `{"builder":"testbuilder"}`,
					Valid:   true,
				},
			},
		},
		StartHour: bigquery.NullTimestamp{
			Timestamp: time.Unix(1689343797, 0),
			Valid:     true,
		},
	}
}

func bqString(value string) bigquery.NullString {
	return bigquery.NullString{StringVal: value, Valid: true}
}

func fakeTestFailure(ID int64, testID, variantHash string) *model.TestFailure {
	return &model.TestFailure{
		ID:                       ID,
		Project:                  "testProject",
		TestID:                   testID,
		VariantHash:              variantHash,
		RefHash:                  "testRefHash",
		RegressionStartPosition:  0,
		RegressionEndPosition:    0,
		StartPositionFailureRate: 0,
		EndPositionFailureRate:   1,
		IsPrimary:                false,
		IsDiverged:               false,
		RedundancyScore:          0,
		StartHour:                time.Unix(1689343797, 0),
	}
}
