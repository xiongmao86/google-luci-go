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

package analysis

import (
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/analysis/experiments/changepoint/testhistory"
)

func TestInformationGainAnalysis(t *testing.T) {
	a := InformationGainPredictor{
		Measure:         MeasureFailureRate,
		ChangepointCost: 3,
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
		segments := IdentifySegments(cps, changepoints)
		So(segments, ShouldResemble, []Segment{{
			StartIndex: 0,
			EndIndex:   2,
			Fails:      0,
			Total:      5,
		}, {
			StartIndex: 3,
			EndIndex:   5,
			Fails:      5,
			Total:      5,
		}})
	})
	Convey("Pass to fail transition 2", t, func() {
		passes := []int{1, 1, 0, 0}
		runs := []int{1, 1, 1, 1}
		cps := commitPositions(passes, runs)
		results := a.IdentifyChangepoints(cps)
		So(results, ShouldResemble, []int(nil))
	})
	Convey("Flake", t, func() {
		passes := []int{0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0}
		runs := []int{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}
		cps := commitPositions(passes, runs)
		results := a.IdentifyChangepoints(cps)
		So(results, ShouldResemble, []int(nil))
	})
	Convey("Pass to fail transition 4", t, func() {
		passes := []int{1, 2, 1, 1, 1, 3, 1, 1, 5, 1, 1, 1, 3, 1, 1, 1, 1, 3, 2, 1, 2, 0}
		runs := []int{1, 2, 1, 1, 1, 3, 1, 1, 5, 1, 1, 1, 3, 1, 1, 1, 1, 3, 2, 1, 2, 1}
		cps := commitPositions(passes, runs)
		results := a.IdentifyChangepoints(cps)
		So(results, ShouldResemble, []int(nil))
	})
}

func BenchmarkEntropy(b *testing.B) {
	for i := 0; i < b.N; i++ {
		// 58 ns.
		EntropyBinary(2000, 10)
	}
}

func BenchmarkInformationGain(b *testing.B) {
	b.StopTimer()
	a := InformationGainPredictor{
		Measure:         MeasureFailureRate,
		ChangepointCost: 2.0,
		EstimationOptions: EstimationOptions{
			Alpha: 0.5,
			Beta:  0.5,
		},
	}

	cps := largeTestData()
	b.StartTimer()
	for i := 0; i < b.N; i++ {
		a.IdentifyChangepoints(cps)
	}
}

func commitPositions(passes, runs []int) []testhistory.CommitPosition {
	if len(passes) != len(runs) {
		panic("length mismatch between passes and fails")
	}
	result := make([]testhistory.CommitPosition, 0, len(passes))
	for i := range passes {
		result = append(result, testhistory.CommitPosition{
			Position:           1234 + i*3,
			HasUnexpectedCount: runs[i] - passes[i],
			TotalCount:         runs[i],
		})
	}
	return result
}
