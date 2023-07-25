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

	"cloud.google.com/go/bigquery"
	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/bisection/internal/lucianalysis"
	tpb "go.chromium.org/luci/bisection/task/proto"
	"go.chromium.org/luci/gae/impl/memory"
)

func TestFailureDetection(t *testing.T) {
	t.Parallel()
	c := memory.Use(context.Background())
	Convey("No error", t, func() {
		analysisClient := &fakeLUCIAnalysisClient{}
		d := TestFailureDetector{Lucianalysis: analysisClient}
		task := &tpb.TestFailureDetectionTask{
			Project:          "testProject",
			VariantPredicate: &tpb.VariantPredicate{},
		}
		analysisClient.testFailuresByProject["testProject"] = []*lucianalysis.BuilderRegressionGroup{
			{
				RefHash:                  bigquery.NullString{},
				Ref:                      &lucianalysis.Ref{},
				RegressionStartPosition:  bigquery.NullInt64{},
				RegressionEndPosition:    bigquery.NullInt64{},
				StartPositionFailureRate: 0,
				EndPositionFailureRate:   0,
				TestVariants:             []*lucianalysis.TestVariant{},
				StartHour:                bigquery.NullTimestamp{},
			},
		}
		err := d.Find(c, task)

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
		RefHash:                  bqString(),
		Ref:                      &lucianalysis.Ref{},
		RegressionStartPosition:  bigquery.NullInt64{},
		RegressionEndPosition:    bigquery.NullInt64{},
		StartPositionFailureRate: 0,
		EndPositionFailureRate:   0,
		TestVariants: []*lucianalysis.TestVariant{
			{
				TestID:      bigquery.NullString{},
				VariantHash: bigquery.NullString{},
				Variant:     bigquery.NullJSON{},
			},
		},
		StartHour: bigquery.NullTimestamp{},
	}
}

func bqString(value string) bigquery.NullString {
	return bigquery.NullString{StringVal: value, Valid: true}
}
