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
	"math"

	"go.chromium.org/luci/analysis/experiments/changepoint/testhistory"
)

type BayesianPredictor struct {
	ChangepointLikelihood float64
	EstimationOptions     EstimationOptions
}

func (p BayesianPredictor) Instantiate() Predictor {
	return p
}

func (p BayesianPredictor) Predict(history []testhistory.CommitPosition) Prediction {
	changepoints := p.IdentifyChangepoints(history)
	return PredictionsFromChangepoints(history, changepoints, p.EstimationOptions)
}

func (a BayesianPredictor) FindBestChangepoint(history []testhistory.CommitPosition) (relativeLikelihood float64, position int) {
	length := len(history)

	// Results from first tries.
	totalHasUnexpected := 0
	totalRuns := 0

	// Results from retries.
	totalUnexpectedAfterRetry := 0
	totalRetried := 0

	for _, cp := range history {
		totalHasUnexpected += cp.HasUnexpectedCount
		totalRuns += cp.TotalCount

		for _, v := range cp.Verdicts {
			if v.ResultCount > 1 {
				totalRetried += 1
				if v.ResultCount == v.UnexpectedResultCount {
					totalUnexpectedAfterRetry += 1
				}
			}
		}
	}

	const firstTryAlpha = 0.3
	const firstTryBeta = 0.5
	firstTrySL := NewSequenceLikelihood(firstTryAlpha, firstTryBeta)

	const retryAlpha = 0.5
	const retryBeta = 0.5
	retrySL := NewSequenceLikelihood(retryAlpha, retryBeta)

	prioriLikelihood := firstTrySL.LogLikelihood(totalHasUnexpected, totalRuns) + retrySL.LogLikelihood(totalUnexpectedAfterRetry, totalRetried)

	// bestChangepoint represents the index of the best changepoint.
	// The changepoint is said to occur before the corresponding slice
	// element, so that results[:bestChangepoint] and results[bestChangepoint:]
	// represents the two distinct test history series divided by the changepoint.
	bestChangepoint := 0

	bestLikelihood := -math.MaxFloat64

	// leftUnexpected stores the total number of unexpected verdicts in commitPositions[0...i-1 (inclusive)]
	leftUnexpected := 0
	// leftRuns stores the total number of verdicts in commitPositions[0...i-1 (inclusive)]
	leftRuns := 0

	leftRetried := 0
	leftUnexpectedAfterRetry := 0

	// Whether the last history step resulted in the addition
	// of the following quantities.
	hadLeftExpected := false
	hadLeftUnexpected := false
	hadLeftExpectedAfterRetry := false
	hadLeftUnexpectedAfterRetry := false

	for i := 1; i < length; i++ {
		deltaLeftRuns := history[i-1].TotalCount
		deltaLeftUnexpected := history[i-1].HasUnexpectedCount
		deltaLeftRetried := 0
		deltaLeftUnexpectedAfterRetry := 0
		for _, v := range history[i-1].Verdicts {
			if v.ResultCount > 1 {
				deltaLeftRetried += 1
				if v.ResultCount == v.UnexpectedResultCount {
					deltaLeftUnexpectedAfterRetry += 1
				}
			}
		}

		leftRuns += deltaLeftRuns
		leftUnexpected += deltaLeftUnexpected
		leftRetried += deltaLeftRetried
		leftUnexpectedAfterRetry += deltaLeftUnexpectedAfterRetry

		hasLeftExpected := (deltaLeftRuns-deltaLeftUnexpected > 0)
		hasLeftUnexpected := (deltaLeftUnexpected > 0)
		hasLeftExpectedAfterRetry := (deltaLeftRetried-deltaLeftUnexpectedAfterRetry > 0)
		hasLeftUnexpectedAfterRetry := deltaLeftUnexpectedAfterRetry > 0

		shouldProcess := (hadLeftUnexpected && hasLeftExpected) ||
			(hadLeftExpected && hasLeftUnexpected) ||
			(hadLeftExpectedAfterRetry && hasLeftUnexpectedAfterRetry) ||
			(hadLeftUnexpectedAfterRetry && hasLeftExpectedAfterRetry)
		if deltaLeftRuns > 0 {
			hadLeftExpected = hasLeftExpected
			hadLeftUnexpected = hasLeftUnexpected
		}
		if deltaLeftRetried > 0 {
			hadLeftExpectedAfterRetry = hasLeftExpectedAfterRetry
			hadLeftUnexpectedAfterRetry = hasLeftUnexpectedAfterRetry
		}
		if !shouldProcess {
			continue
		}

		rightRuns := totalRuns - leftRuns
		rightUnexpected := totalHasUnexpected - leftUnexpected

		rightRetried := totalRetried - leftRetried
		rightUnexpectedAfterRetry := totalUnexpectedAfterRetry - leftUnexpectedAfterRetry

		leftLikelihood := firstTrySL.LogLikelihood(leftUnexpected, leftRuns) + retrySL.LogLikelihood(leftUnexpectedAfterRetry, leftRetried)
		rightLikelihood := firstTrySL.LogLikelihood(rightUnexpected, rightRuns) + retrySL.LogLikelihood(rightUnexpectedAfterRetry, rightRetried)

		// The likelihood of the sequence with a changepoint at this position.
		conditionalLikelihood := leftLikelihood + rightLikelihood

		if conditionalLikelihood > bestLikelihood {
			bestChangepoint = i
			bestLikelihood = conditionalLikelihood
		}
	}

	return bestLikelihood - prioriLikelihood, bestChangepoint
}

func (a BayesianPredictor) IdentifyChangepoints(history []testhistory.CommitPosition) []int {
	relativeLikelihood, bestChangepoint := a.FindBestChangepoint(history)
	if (relativeLikelihood + math.Log(a.ChangepointLikelihood)) <= 0 {
		// Do not split.
		return nil
	}

	// Identify further split points on the left and right hand sides, recursively.
	result := a.IdentifyChangepoints(history[:bestChangepoint])
	result = append(result, bestChangepoint)
	rightChangepoints := a.IdentifyChangepoints(history[bestChangepoint:])
	for _, changepoint := range rightChangepoints {
		// Adjust the offset of splitpoints in the right half,
		// from being relative to the start of the right half
		// to being relative to the start of the entire history.
		result = append(result, changepoint+bestChangepoint)
	}

	return result
}
