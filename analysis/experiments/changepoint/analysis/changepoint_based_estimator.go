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

package analysis

import (
	"go.chromium.org/luci/analysis/experiments/changepoint/testhistory"
)

func PredictionsFromChangepoints(history []testhistory.CommitPosition, changepoints []int, opts EstimationOptions, numReasons int) Prediction {
	segments := IdentifySegments(history, changepoints)

	estimator := NewEstimator(opts, numReasons)

	estimate := func(segment Segment) {
		estimator.Reset()
		for i := segment.StartIndex; i <= segment.EndIndex; i++ {
			estimator.AddSample(history[i])
		}
	}

	estimates := make([]Estimate, len(history))

	currentSegmentIndex := 0
	currentSegment := segments[0]

	estimate(currentSegment)
	currentEstimate := estimator.Estimate()

	for i := range history {
		// N.B. EndIndex is inclusive, but as we are estimating the probability
		// of the test verdict after the current index passing (i.e. estimating
		// at i + 0.5), we need to move to the next segment early.
		if (i >= currentSegment.StartIndex && i < currentSegment.EndIndex) || (currentSegmentIndex+1 == len(segments)) {
			estimates[i] = currentEstimate
		} else {
			if i != currentSegment.EndIndex || i+1 != segments[currentSegmentIndex+1].StartIndex {
				panic("Logic error")
			}
			lastEstimate := currentEstimate

			currentSegmentIndex++
			currentSegment = segments[currentSegmentIndex]
			estimate(currentSegment)

			currentEstimate = estimator.Estimate()

			// Predicting between segments. Take the average of the last segment and next segment estimates.
			estimates[i] = averageEstimates(currentEstimate, lastEstimate)
		}
	}
	return Prediction{
		ByTimestep:         estimates,
		IsChangepointBased: true,
		Changepoints:       changepoints,
	}
}

func averageEstimates(a Estimate, b Estimate) Estimate {
	return Estimate{
		Overall:       (a.Overall + b.Overall) / 2.0,
		PerReason:     averageEstimateSlices(a.PerReason, b.PerReason),
		PrimaryReason: averageEstimateSlices(a.PrimaryReason, b.PrimaryReason),
	}
}

func averageEstimateSlices(a, b []float64) []float64 {
	if len(a) != len(b) {
		panic("mismatched estimate lengths")
	}
	result := make([]float64, len(a))
	for i := range result {
		result[i] = (a[i] + b[i]) / 2.0
	}
	return result
}

func IdentifySegments(history []testhistory.CommitPosition, changepoints []int) []Segment {
	// When converting changepoints to segments, add a point
	// for the end element so that we generate segments
	// up to the last run.
	changepoints = append(changepoints, len(history))

	var segments []Segment
	lastChangepoint := 0
	for _, changepoint := range changepoints {
		failCount := 0
		totalCount := 0
		for i := lastChangepoint; i < changepoint; i++ {
			failCount += history[i].HasUnexpectedCount
			totalCount += history[i].TotalCount
		}

		segments = append(segments, Segment{
			StartIndex: lastChangepoint,
			EndIndex:   changepoint - 1,
			Fails:      failCount,
			Total:      totalCount,
		})
		lastChangepoint = changepoint
	}
	return segments
}
