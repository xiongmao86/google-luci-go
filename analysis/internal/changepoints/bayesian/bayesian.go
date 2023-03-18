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

// Package bayesian implements bayesian analysis for detecting changepoints.
package bayesian

import (
	"math"
)

// EstimationOptions specify the way in which estimates should be produced
// from a sample.
// This sample may be the test results between two changepoints, or from a
// sliding window.
// See go/bayesian-changepoint-estimation for details.
type EstimationOptions struct {
	// Alpha parameter of Beta distribution that describes the prior of the
	// failure rate estimate (for overall failure reate and per-reason failure
	// rate estimates).
	Alpha float64
	// Beta parameter of the Beta distribution that describes the prior of the
	// failure rate estimate  (for overall failure reate and per-reason failure
	// rate estimates).
	Beta float64
}

type BayesianPredictor struct {
	// Threshold for creating new changepoints.
	ChangepointLikelihood float64
	EstimationOptions     EstimationOptions
}

// FindBestChangepoint returns a single position that has the highest
// likelihood of being the changepoint.
// To speed up the process, we only consider positions that have different
// test results from their previous positions. For example, if the previous
// position has no unexpected results, and the current positions has some
// unexpected results.
func (a BayesianPredictor) FindBestChangepoint(history []*CommitPosition) (relativeLikelihood float64, position int) {
	length := len(history)
	// Results from first tries.
	totalHasUnexpected := 0
	totalRuns := 0
	// Results from retries.
	totalUnexpectedAfterRetry := 0
	totalRetried := 0
	for _, cp := range history {
		totalHasUnexpected += cp.VerdictWithUnexpectedResultCount
		totalRuns += cp.VerdictCount
		r, u := cp.retriesCount()
		totalRetried += r
		totalUnexpectedAfterRetry += u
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
	// represents the two distinct test history series divided by the
	// changepoint.
	bestChangepoint := 0
	bestLikelihood := -math.MaxFloat64
	// leftUnexpected stores the total number of unexpected verdicts in
	// commitPositions[0...i-1 (inclusive)]
	leftUnexpected := 0
	// leftRuns stores the total number of verdicts in
	// commitPositions[0...i-1 (inclusive)]
	leftRuns := 0
	leftRetried := 0
	leftUnexpectedAfterRetry := 0
	// Whether the previous commit had any of the following attributes.
	hadExpected := false
	hadUnexpected := false
	hadExpectedAfterRetry := false
	hadUnexpectedAfterRetry := false
	for i := 1; i < length; i++ {
		deltaLeftRuns := history[i-1].VerdictCount
		deltaLeftUnexpected := history[i-1].VerdictWithUnexpectedResultCount
		deltaLeftRetried, deltaLeftUnexpectedAfterRetry := history[i-1].retriesCount()
		leftRuns += deltaLeftRuns
		leftUnexpected += deltaLeftUnexpected
		leftRetried += deltaLeftRetried
		leftUnexpectedAfterRetry += deltaLeftUnexpectedAfterRetry

		// hasExpected represents if the current commit position has any
		// expected verdicts.
		hasExpected := (history[i].VerdictCount-history[i].VerdictWithUnexpectedResultCount > 0)

		// hasUnexpected represents if the current commit position has any
		// unexpected verdicts.
		hasUnexpected := (history[i].VerdictWithUnexpectedResultCount > 0)

		r, u := history[i].retriesCount()
		// hasExpectedAfterRetry represents if the current commit position has any
		// expected verdict after retries
		hasExpectedAfterRetry := (r-u > 0)
		// hasUnexpectedAfterRetry represents if the current commit position has
		// any unexpected verdict after retries
		hasUnexpectedAfterRetry := (u > 0)

		shouldProcess := (hadUnexpected && hasExpected) ||
			(hadExpected && hasUnexpected) ||
			(hadExpectedAfterRetry && hasUnexpectedAfterRetry) ||
			(hadUnexpectedAfterRetry && hasExpectedAfterRetry)
		if history[i].VerdictCount > 0 {
			hadExpected = hasExpected
			hadUnexpected = hasUnexpected
		}
		if r > 0 {
			hadExpectedAfterRetry = hasExpectedAfterRetry
			hadUnexpectedAfterRetry = hasUnexpectedAfterRetry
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

// IdentifyChangepoints identifies all changepoint positions for given commit
// history.
func (a BayesianPredictor) IdentifyChangepoints(history []*CommitPosition) []int {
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
