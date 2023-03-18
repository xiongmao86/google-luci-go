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
)

func TestBayesianAnalysis(t *testing.T) {
	a := BayesianPredictor{
		ChangepointLikelihood: 0.01,
		EstimationOptions: EstimationOptions{
			Alpha: 0.5,
			Beta:  0.5,
		},
	}
	Convey("Pass to fail transition 1", t, func() {
		passes := []int{2, 2, 1, 0, 0, 0}
		runs := []int{2, 2, 1, 1, 2, 2}
		cps := commitPositions(passes, runs)
		changepoints := a.IdentifyChangepoints(cps)
		So(changepoints, ShouldResemble, []int{3})
	})

	Convey("Pass to fail transition 2", t, func() {
		passes := []int{2, 2, 0, 0, 0, 0}
		runs := []int{2, 2, 1, 1, 2, 2}
		cps := commitPositions(passes, runs)
		changepoints := a.IdentifyChangepoints(cps)
		So(changepoints, ShouldResemble, []int{2})
	})

	Convey("Pass to fail to pass transition", t, func() {
		passes := []int{2, 2, 3, 2, 3, 0, 0, 0, 0, 0, 0, 0, 2, 2}
		runs := []int{2, 2, 3, 2, 3, 1, 1, 2, 2, 3, 2, 3, 2, 2}
		cps := commitPositions(passes, runs)
		changepoints := a.IdentifyChangepoints(cps)
		So(changepoints, ShouldResemble, []int{5, 12})
	})

	Convey("Pass to flake transition", t, func() {
		passes := []int{2, 2, 2, 2, 2, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}
		runs := []int{2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2}
		cps := commitPositions(passes, runs)
		changepoints := a.IdentifyChangepoints(cps)
		So(changepoints, ShouldResemble, []int{6})
	})

	Convey("Flake to fail transition", t, func() {
		passes := []int{1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
		runs := []int{2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2}
		cps := commitPositions(passes, runs)
		changepoints := a.IdentifyChangepoints(cps)
		So(changepoints, ShouldResemble, []int{6})
	})

	Convey("All pass", t, func() {
		passes := []int{2, 2, 2, 2, 2, 2, 2, 2}
		runs := []int{2, 2, 2, 2, 2, 2, 2, 2}
		cps := commitPositions(passes, runs)
		changepoints := a.IdentifyChangepoints(cps)
		So(len(changepoints), ShouldEqual, 0)
	})

	Convey("All fail", t, func() {
		passes := []int{0, 0, 0, 0, 0, 0, 0, 0}
		runs := []int{2, 2, 2, 2, 2, 2, 2, 2}
		cps := commitPositions(passes, runs)
		changepoints := a.IdentifyChangepoints(cps)
		So(len(changepoints), ShouldEqual, 0)
	})

	Convey("Flake", t, func() {
		passes := []int{1, 0, 1, 0, 0, 1, 0, 2}
		runs := []int{2, 2, 2, 2, 2, 2, 2, 2}
		cps := commitPositions(passes, runs)
		changepoints := a.IdentifyChangepoints(cps)
		So(len(changepoints), ShouldEqual, 0)
	})

	Convey("Retry", t, func() {
		successWithRetries := []bool{true, true, true, true, true, true, true, true, false, false, false, false, false, false, false, false}
		cps := commitPositionsWithRetry(successWithRetries)
		changepoints := a.IdentifyChangepoints(cps)
		So(changepoints, ShouldResemble, []int{8})
	})
}

func commitPositions(passes, runs []int) []*CommitPosition {
	if len(passes) != len(runs) {
		panic("length mismatch between passes and fails")
	}
	result := make([]*CommitPosition, 0, len(passes))
	for i := range passes {
		result = append(result, &CommitPosition{
			Position:                         1234 + i*3,
			VerdictCount:                     runs[i],
			VerdictWithUnexpectedResultCount: runs[i] - passes[i],
		})
	}
	return result
}

func commitPositionsWithRetry(successWithRetries []bool) []*CommitPosition {
	result := make([]*CommitPosition, 0, len(successWithRetries))
	for i := range successWithRetries {
		failedResult := 2
		if successWithRetries[i] {
			failedResult = 1
		}
		result = append(result, &CommitPosition{
			Position:                         1234 + i*3,
			VerdictCount:                     1,
			VerdictWithUnexpectedResultCount: 1,
			Verdicts: []Verdict{
				{
					ResultCount:           2,
					UnexpectedResultCount: failedResult,
				},
			},
		})
	}
	return result
}
