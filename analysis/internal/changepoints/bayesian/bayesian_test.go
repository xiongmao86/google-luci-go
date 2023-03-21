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

package bayesian

import (
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/analysis/internal/changepoints"
)

func TestBayesianAnalysis(t *testing.T) {
	a := BayesianPredictor{
		ChangepointLikelihood: 0.01,
		HasUnexpectedPrior: BetaDistribution{
			Alpha: 0.3,
			Beta:  0.5,
		},
		UnexpectedAfterRetryPrior: BetaDistribution{
			Alpha: 0.5,
			Beta:  0.5,
		},
	}
	Convey("Pass to fail transition 1", t, func() {
		var (
			positions     = []int{1, 2, 3, 4, 5, 6}
			total         = []int{2, 2, 1, 1, 2, 2}
			hasUnexpected = []int{0, 0, 0, 1, 2, 2}
		)
		vs := verdicts(positions, total, hasUnexpected)
		changepoints := a.IdentifyChangepoints(vs)
		So(changepoints, ShouldResemble, []int{3})
	})

	Convey("Pass to fail transition 2", t, func() {
		var (
			positions     = []int{1, 2, 3, 4, 5, 6}
			total         = []int{2, 2, 1, 1, 2, 2}
			hasUnexpected = []int{0, 0, 1, 1, 2, 2}
		)
		vs := verdicts(positions, total, hasUnexpected)
		changepoints := a.IdentifyChangepoints(vs)
		So(changepoints, ShouldResemble, []int{2})
	})

	Convey("Pass to flake transition", t, func() {
		var (
			positions     = []int{1, 1, 2, 2, 2, 2}
			total         = []int{3, 3, 1, 2, 3, 3}
			hasUnexpected = []int{0, 0, 0, 2, 3, 3}
		)
		vs := verdicts(positions, total, hasUnexpected)
		changepoints := a.IdentifyChangepoints(vs)
		So(changepoints, ShouldResemble, []int{2})
	})

	Convey("Pass to fail to pass transition", t, func() {
		var (
			positions     = []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14}
			total         = []int{2, 2, 3, 2, 3, 1, 1, 2, 2, 3, 2, 3, 2, 2}
			hasUnexpected = []int{0, 0, 0, 0, 0, 1, 1, 2, 2, 3, 2, 3, 0, 0}
		)
		vs := verdicts(positions, total, hasUnexpected)
		changepoints := a.IdentifyChangepoints(vs)
		So(changepoints, ShouldResemble, []int{5, 12})
	})

	Convey("Pass to flake transition", t, func() {
		var (
			positions     = []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
			total         = []int{2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2}
			hasUnexpected = []int{0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}
		)
		vs := verdicts(positions, total, hasUnexpected)
		changepoints := a.IdentifyChangepoints(vs)
		So(changepoints, ShouldResemble, []int{6})
	})

	Convey("Flake to fail transition", t, func() {
		var (
			positions     = []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
			total         = []int{2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2}
			hasUnexpected = []int{1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2}
		)
		vs := verdicts(positions, total, hasUnexpected)
		changepoints := a.IdentifyChangepoints(vs)
		So(changepoints, ShouldResemble, []int{6})
	})

	Convey("Pass consistently", t, func() {
		var (
			positions     = []int{1, 2, 3, 4, 5, 6, 7, 8}
			total         = []int{2, 2, 2, 2, 2, 2, 2, 2}
			hasUnexpected = []int{0, 0, 0, 0, 0, 0, 0, 0}
		)
		vs := verdicts(positions, total, hasUnexpected)
		changepoints := a.IdentifyChangepoints(vs)
		So(len(changepoints), ShouldEqual, 0)
	})

	Convey("Fail consistently", t, func() {
		var (
			positions     = []int{1, 2, 3, 4, 5, 6, 7, 8}
			total         = []int{2, 2, 2, 2, 2, 2, 2, 2}
			hasUnexpected = []int{2, 2, 2, 2, 2, 2, 2, 2}
		)
		vs := verdicts(positions, total, hasUnexpected)
		changepoints := a.IdentifyChangepoints(vs)
		So(len(changepoints), ShouldEqual, 0)
	})

	Convey("Flake", t, func() {
		var (
			positions     = []int{1, 2, 3, 4, 5, 6, 7, 8}
			total         = []int{2, 2, 2, 2, 2, 2, 2, 2}
			hasUnexpected = []int{1, 0, 1, 0, 0, 1, 0, 2}
		)
		vs := verdicts(positions, total, hasUnexpected)
		changepoints := a.IdentifyChangepoints(vs)
		So(len(changepoints), ShouldEqual, 0)
	})

	Convey("(Fail, Pass after retry) to (Fail, Fail after retry)", t, func() {
		var (
			positions            = []int{1, 2, 3, 4, 5, 6, 7, 8}
			total                = []int{2, 2, 2, 2, 2, 2, 2, 2}
			hasUnexpected        = []int{2, 2, 2, 2, 2, 2, 2, 2}
			retries              = []int{2, 2, 2, 2, 2, 2, 2, 2}
			unexpectedAfterRetry = []int{0, 0, 0, 0, 2, 2, 2, 2}
		)
		vs := verdictsWithRetries(positions, total, hasUnexpected, retries, unexpectedAfterRetry)
		changepoints := a.IdentifyChangepoints(vs)
		So(changepoints, ShouldResemble, []int{4})
	})

	Convey("(Fail, Fail after retry) consistently", t, func() {
		var (
			positions            = []int{1, 2, 3, 4, 5, 6, 7, 8}
			total                = []int{2, 2, 2, 2, 2, 2, 2, 2}
			hasUnexpected        = []int{2, 2, 2, 2, 2, 2, 2, 2}
			retries              = []int{2, 2, 2, 2, 2, 2, 2, 2}
			unexpectedAfterRetry = []int{2, 2, 2, 2, 2, 2, 2, 2}
		)
		vs := verdictsWithRetries(positions, total, hasUnexpected, retries, unexpectedAfterRetry)
		changepoints := a.IdentifyChangepoints(vs)
		So(len(changepoints), ShouldEqual, 0)
	})

	Convey("(Fail, Fail after retry) to (Fail, Flaky on retry)", t, func() {
		var (
			// The changepoint should be detected between commit positions 3 and 5.
			positions            = []int{1, 2, 3, 5, 5, 5, 7, 7}
			total                = []int{3, 3, 3, 1, 3, 3, 3, 3}
			hasUnexpected        = []int{3, 3, 3, 1, 3, 3, 3, 3}
			retries              = []int{3, 3, 3, 1, 3, 3, 3, 3}
			unexpectedAfterRetry = []int{3, 3, 3, 1, 0, 0, 1, 1}
		)
		vs := verdictsWithRetries(positions, total, hasUnexpected, retries, unexpectedAfterRetry)
		changepoints := a.IdentifyChangepoints(vs)
		So(changepoints, ShouldResemble, []int{3})
	})
}

func verdicts(positions, total, hasUnexpected []int) []changepoints.PositionVerdict {
	retried := make([]int, len(total))
	unexpectedAfterRetry := make([]int, len(total))
	return verdictsWithRetries(positions, total, hasUnexpected, retried, unexpectedAfterRetry)
}

func verdictsWithRetries(positions, total, hasUnexpected, retried, unexpectedAfterRetry []int) []changepoints.PositionVerdict {
	if len(total) != len(hasUnexpected) {
		panic("length mismatch between total and hasUnexpected")
	}
	result := make([]changepoints.PositionVerdict, 0, len(total))
	for i := range total {
		// From top to bottom, these are increasingly restrictive.
		totalCount := total[i]                          // Total number of test runs in this verdict.
		hasUnexpectedCount := hasUnexpected[i]          // How many of those test runs had at least one unexpected result.
		retriedCount := retried[i]                      // As above, plus at least two results in total.
		unexpectedAfterRetry := unexpectedAfterRetry[i] // As above, plus all test runs have only unexpected results.

		verdict := changepoints.PositionVerdict{
			CommitPosition: positions[i],
		}
		if hasUnexpectedCount == 0 && totalCount == 1 {
			verdict.IsSimpleExpected = true
		} else {
			verdict.Details = changepoints.VerdictDetails{
				Runs: []changepoints.Run{
					{
						// Duplicate result, should be ignored.
						IsDuplicate:           true,
						ExpectedResultCount:   5,
						UnexpectedResultCount: 5,
					},
				},
			}
			for i := 0; i < totalCount; i++ {
				if i < unexpectedAfterRetry {
					verdict.Details.Runs = append(verdict.Details.Runs, changepoints.Run{
						UnexpectedResultCount: 2,
					})
				} else if i < retriedCount {
					verdict.Details.Runs = append(verdict.Details.Runs, changepoints.Run{
						UnexpectedResultCount: 1,
						ExpectedResultCount:   1,
					})
				} else if i < hasUnexpectedCount {
					verdict.Details.Runs = append(verdict.Details.Runs, changepoints.Run{
						UnexpectedResultCount: 1,
					})
				} else {
					verdict.Details.Runs = append(verdict.Details.Runs, changepoints.Run{
						ExpectedResultCount: 1,
					})
				}
			}
		}
		result = append(result, verdict)
	}
	return result
}
