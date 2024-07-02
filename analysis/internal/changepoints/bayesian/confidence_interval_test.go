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

	"go.chromium.org/luci/analysis/internal/changepoints/inputbuffer"
	"go.chromium.org/luci/analysis/internal/changepoints/model"

	. "github.com/smartystreets/goconvey/convey"
)

func TestChangePointPositionConfidenceInterval(t *testing.T) {
	a := ChangepointPredictor{
		HasUnexpectedPrior: BetaDistribution{
			Alpha: 0.3,
			Beta:  0.5,
		},
		UnexpectedAfterRetryPrior: BetaDistribution{
			Alpha: 0.5,
			Beta:  0.5,
		},
	}
	Convey("6 commit positions, each with 1 verdict", t, func() {
		var (
			positions     = []int{1, 2, 3, 4, 5, 6}
			total         = []int{2, 2, 1, 1, 2, 2}
			hasUnexpected = []int{0, 0, 0, 1, 2, 2}
		)
		vs := inputbuffer.VerdictRefs(positions, total, hasUnexpected)
		d := a.ChangePointPositionDistribution(vs)
		min, max := d.ConfidenceInterval(0.99)
		So(min, ShouldEqual, 2)
		So(max, ShouldEqual, 5)
	})

	Convey("4 commit positions, 2 verdict each", t, func() {
		var (
			positions     = []int{1, 1, 2, 2, 3, 3, 4, 4}
			total         = []int{2, 2, 2, 2, 2, 2, 2, 2}
			hasUnexpected = []int{0, 0, 0, 0, 1, 1, 1, 1}
		)
		vs := inputbuffer.VerdictRefs(positions, total, hasUnexpected)
		d := a.ChangePointPositionDistribution(vs)
		min, max := d.ConfidenceInterval(0.99)
		So(min, ShouldEqual, 2)
		So(max, ShouldEqual, 4)
	})

	Convey("2 commit position with multiple verdicts each", t, func() {
		var (
			positions     = []int{1, 1, 2, 2, 2, 2}
			total         = []int{3, 3, 1, 2, 3, 3}
			hasUnexpected = []int{0, 0, 0, 2, 3, 3}
		)
		vs := inputbuffer.VerdictRefs(positions, total, hasUnexpected)
		d := a.ChangePointPositionDistribution(vs)
		min, max := d.ConfidenceInterval(0.99)
		// There is only 1 possible position for change point
		So(min, ShouldEqual, 2)
		So(max, ShouldEqual, 2)
	})

	Convey("Pass to flake transition", t, func() {
		var (
			positions     = []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
			total         = []int{2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2}
			hasUnexpected = []int{0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}
		)
		vs := inputbuffer.VerdictRefs(positions, total, hasUnexpected)
		d := a.ChangePointPositionDistribution(vs)
		min, max := d.ConfidenceInterval(0.99)
		So(min, ShouldEqual, 3)
		So(max, ShouldEqual, 14)
	})

	Convey("Flake to fail transition", t, func() {
		var (
			positions     = []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
			total         = []int{2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2}
			hasUnexpected = []int{1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2}
		)
		vs := inputbuffer.VerdictRefs(positions, total, hasUnexpected)
		d := a.ChangePointPositionDistribution(vs)
		min, max := d.ConfidenceInterval(0.99)
		So(min, ShouldEqual, 3)
		So(max, ShouldEqual, 14)
	})

	Convey("(Fail, Pass after retry) to (Fail, Fail after retry)", t, func() {
		var (
			positions            = []int{1, 2, 3, 4, 5, 6, 7, 8}
			total                = []int{2, 2, 2, 2, 2, 2, 2, 2}
			hasUnexpected        = []int{2, 2, 2, 2, 2, 2, 2, 2}
			retries              = []int{2, 2, 2, 2, 2, 2, 2, 2}
			unexpectedAfterRetry = []int{0, 0, 0, 0, 2, 2, 2, 2}
		)
		vs := inputbuffer.VerdictsWithRetriesRefs(positions, total, hasUnexpected, retries, unexpectedAfterRetry)
		d := a.ChangePointPositionDistribution(vs)
		min, max := d.ConfidenceInterval(0.99)
		So(min, ShouldEqual, 4)
		So(max, ShouldEqual, 6)
	})

	Convey("(Fail, Fail after retry) to (Fail, Flaky on retry)", t, func() {
		var (
			positions            = []int{1, 2, 3, 5, 5, 5, 7, 7}
			total                = []int{3, 3, 3, 1, 3, 3, 3, 3}
			hasUnexpected        = []int{3, 3, 3, 1, 3, 3, 3, 3}
			retries              = []int{3, 3, 3, 1, 3, 3, 3, 3}
			unexpectedAfterRetry = []int{3, 3, 3, 1, 0, 0, 1, 1}
		)
		vs := inputbuffer.VerdictsWithRetriesRefs(positions, total, hasUnexpected, retries, unexpectedAfterRetry)
		d := a.ChangePointPositionDistribution(vs)
		min, max := d.ConfidenceInterval(0.99)
		So(min, ShouldEqual, 3)
		So(max, ShouldEqual, 5)
	})
}

func sum(totals []int) int {
	total := 0
	for _, v := range totals {
		total += v
	}
	return total
}

// Output as of July 2024 on Intel Skylake CPU @ 2.00GHz:
// BenchmarkChangePointPositionConfidenceInterval-96    	    1399	    855435 ns/op	   33358 B/op	       4 allocs/op
func BenchmarkChangePointPositionConfidenceInterval(b *testing.B) {
	a := ChangepointPredictor{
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

	var vs []*inputbuffer.Run

	for i := 0; i <= 1000; i++ {
		vs = append(vs, &inputbuffer.Run{
			CommitPosition: int64(i),
			Expected:       inputbuffer.ResultCounts{PassCount: 1},
		})
	}
	for i := 1001; i < 2000; i++ {
		vs = append(vs, &inputbuffer.Run{
			CommitPosition: int64(i),
			Unexpected:     inputbuffer.ResultCounts{FailCount: 1},
		})
	}

	for i := 0; i < b.N; i++ {
		d := a.ChangePointPositionDistribution(vs)
		min, max := d.ConfidenceInterval(0.99)
		if min > 1001 || max < 1001 {
			panic("Invalid result")
		}
	}
}

func TestChangePoints(t *testing.T) {
	Convey("Confidence interval for change points", t, func() {
		a := ChangepointPredictor{
			ChangepointLikelihood: 0.0001,
			HasUnexpectedPrior: BetaDistribution{
				Alpha: 0.3,
				Beta:  0.5,
			},
			UnexpectedAfterRetryPrior: BetaDistribution{
				Alpha: 0.5,
				Beta:  0.5,
			},
		}
		positions := make([]int, 300)
		total := make([]int, 300)
		hasUnexpected := make([]int, 300)
		for i := 0; i < 300; i++ {
			positions[i] = i
			total[i] = 1
			if i >= 100 && i <= 199 {
				hasUnexpected[i] = 1
			}
		}

		vs := inputbuffer.VerdictRefs(positions, total, hasUnexpected)
		cps := a.ChangePoints(vs, ConfidenceIntervalTail)
		So(cps, ShouldResemble, []inputbuffer.ChangePoint{
			{
				NominalIndex: 100,
				PositionDistribution: &model.PositionDistribution{
					99, 99, 99, 99, 100, 100, 100, 100, 100, 100,
					100, 100, 100, 100, 100, 100, 100, 100, 100, 100,
					100, 100, 100, 100, 100, 100, 100, 100, 100, 100,
					100, 100, 100, 100, 100, 100, 100, 100, 100, 100,
					100, 100, 100, 100, 100, 100, 101, 101, 101,
				},
			},
			{
				NominalIndex: 200,
				PositionDistribution: &model.PositionDistribution{
					199, 199, 199, 200, 200, 200, 200, 200, 200, 200,
					200, 200, 200, 200, 200, 200, 200, 200, 200, 200,
					200, 200, 200, 200, 200, 200, 200, 200, 200, 200,
					200, 200, 200, 200, 200, 200, 200, 200, 200, 200,
					200, 200, 200, 200, 200, 201, 201, 201, 201,
				},
			},
		})

		lower, upper := cps[0].PositionDistribution.ConfidenceInterval(0.99)
		So(lower, ShouldEqual, 99)
		So(upper, ShouldEqual, 100)

		lower, upper = cps[1].PositionDistribution.ConfidenceInterval(0.99)
		So(lower, ShouldEqual, 200)
		So(upper, ShouldEqual, 201)
	})
}
