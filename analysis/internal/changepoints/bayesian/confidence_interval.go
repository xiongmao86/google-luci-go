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
	"fmt"
	"math"

	"go.chromium.org/luci/analysis/internal/changepoints/inputbuffer"
	"go.chromium.org/luci/analysis/internal/changepoints/model"
)

const (
	// Confidence interval tail is the default tail value for confidence analysis.
	// 0.005 tail gives 99% confidence interval.
	ConfidenceIntervalTail = 0.005
)

// ChangePointPositionDistribution returns a quantization of the
// change point commit start position probability distribution for
// the given history, assuming it has exactly one changepoint.
//
// See PositionDistribution for interpretation.
//
// For theory background, please see go/bayesian-changepoint-estimation.
func (a ChangepointPredictor) ChangePointPositionDistribution(history []*inputbuffer.Run) *model.PositionDistribution {
	if len(history) == 0 {
		panic("test history is empty")
	}

	// Stores the total for the entire history.
	var total counts
	for _, v := range history {
		total = total.addRun(v)
	}

	// changePointLogLikelihoods stores the log-likelihood of the observing the
	// given test run sequence.
	// i.e. log(P(Y | C = k)),
	// where Y is the observations, and "C = k" means there is a change point at
	// position k.
	// We only store the loglikelihood of positions that mark the start of a new
	// commit, positions that are not the start of a new commit will be skipped.
	// Store changePointPositions so we can map back to the original position later.
	changePointPositions := make([]int64, 0, len(history))
	changePointLogLikelihoods := make([]float64, 0, len(history))

	// Create SequenceLikelihood to calculate the likelihood.
	firstTrySL := NewSequenceLikelihood(a.HasUnexpectedPrior)
	retrySL := NewSequenceLikelihood(a.UnexpectedAfterRetryPrior)

	// left counts the statistics to the left of a position.
	var left counts

	// Advance past the first commit position.
	i, pending := nextPosition(history, 0)
	left = left.add(pending)

	for i < len(history) {
		// right counts the statistics from [i:].
		right := total.subtract(left)
		leftLikelihood := firstTrySL.LogLikelihood(left.HasUnexpected, left.Runs) + retrySL.LogLikelihood(left.UnexpectedAfterRetry, left.Retried)
		rightLikelihood := firstTrySL.LogLikelihood(right.HasUnexpected, right.Runs) + retrySL.LogLikelihood(right.UnexpectedAfterRetry, right.Retried)

		// conditionalLikelihood is log(P(Y | C = i)).
		conditionalLikelihood := leftLikelihood + rightLikelihood
		changePointPositions = append(changePointPositions, history[i].CommitPosition)
		changePointLogLikelihoods = append(changePointLogLikelihoods, conditionalLikelihood)

		// Advance to the next commit position.
		nextIndex, pending := nextPosition(history, i)
		left = left.add(pending)
		i = nextIndex
	}

	// totalLogLikelihood calculates log(P(Y)) - log (1/D).
	// where D is the length of changePointLogLikelihoods.
	// P(Y) = SUM OVER k of P(C = k AND Y)
	//      = SUM OVER k of ((P(Y | C = k)*P(C = k))
	//      = SUM OVER k of ((P(Y | C = k)* 1/D)
	//      = 1/D * SUM OVER k of (P(Y | C = k)
	// because we assume a uniform distribution for the prior
	// of the changepoint position, P(C = k).
	// And so
	// log(P(Y)) = log(1/D * SUM OVER k of (P(Y | C = k))
	//           = log(1/D) + log(SUM OVER k of (P(Y | C = k)))
	//           = log(1/D) + totalLogLikelihood
	totalLogLikelihood := addLogLikelihoods(changePointLogLikelihoods)

	// Accumulates the likelihood of P(C <= k | Y).
	cumulativeLikelihood := 0.0

	var result model.PositionDistribution
	// resultIndex is the next slot in result we are looking to fill.
	resultIndex := 0
	// leftTailProbabilityTarget is the P(c <= k | Y) target we are aiming for
	// to fill the next index in result.
	// Once we find it, we will store the value of k that produces it in result.
	leftTailProbabilityTarget := model.LeftTailProbability(resultIndex)

	for k := 0; k < len(changePointLogLikelihoods); k++ {
		// Calculates P(C = k | Y).
		// P (C = k | Y) = P(C = k AND Y) / P(Y)
		//               = P(Y | C = k) * P(C = k) / P(Y)
		//               = P(Y | C = k) * (1 / D) / P(Y)
		//               = exp (log (P(Y | C = k) * (1 / D) / P(Y)))
		//               = exp (log(P(Y | C = k) + log (1/D) - log (P(Y))
		//               = exp (changePointLogLikelihoods[k] + log (1/D) - log(P(Y))
		//               = exp (changePointLogLikelihoods[k] + log (1/D) - (log(1/D) + totalLogLikelihood))
		//               = exp (changePointLogLikelihoods[k] - totalLogLikelihood)
		changePointLikelihood := math.Exp(changePointLogLikelihoods[k] - totalLogLikelihood)
		// Accumulate P(C <= k | Y).
		cumulativeLikelihood += changePointLikelihood

		// Fill in the position distribution as we exceed the target
		// for the left tail probability corresponding to each result index.
		for cumulativeLikelihood >= leftTailProbabilityTarget && resultIndex < len(result) {
			// The accumulation until the previous position did not exceed
			// the cumulative probability target, but once we include this
			// position it does exceed.
			// I.E. P(C <= k-1 | Y) < leftTailProbabilityTarget but
			//      P(C <= k | Y) >= leftTailProbabilityTarget
			//
			// As the interpretation of the final confidence interval upper and
			// lower bounds is inclusive (not exclusive), record the current commit
			// position, not the previous or next one.
			result[resultIndex] = changePointPositions[k]

			resultIndex++
			if resultIndex < len(result) {
				leftTailProbabilityTarget = model.LeftTailProbability(resultIndex)
			}
		}
	}

	if resultIndex < len(result) {
		// This should not happen. So long as cumulativeLikelihood exceeds
		// model.LeftTailProbability[model.TailLikelihoodsLength-1], all positions in
		// result should be filled in. We actually expect cumulativeLikelihood = 1.0
		// at this point barring any floating point imprecisions.
		// It is not believed floating point precisions can exceed the
		// maximum this method can tolerate (as at writing 1.0-0.9995=0.0005).
		panic(fmt.Errorf("result not filled in, final cumulative likelihood = %v",
			cumulativeLikelihood))
	}

	return &result
}

// ChangePoints runs change point detection and confidence
// interval analysis for history.
// history is sorted by commit position ascendingly (oldest commit first).
func (a ChangepointPredictor) ChangePoints(history []*inputbuffer.Run, tail float64) []inputbuffer.ChangePoint {
	changePointIndices := a.identifyChangePoints(history)

	// For simplicity, we add a fake index to the end.
	ids := make([]int, len(changePointIndices)+1)
	copy(ids, changePointIndices)
	ids[len(ids)-1] = len(history)

	result := []inputbuffer.ChangePoint{}
	startIndex := 0
	for i := 1; i < len(ids); i++ {
		runs := history[startIndex:ids[i]]
		dist := a.ChangePointPositionDistribution(runs)
		result = append(result, inputbuffer.ChangePoint{
			NominalIndex:         ids[i-1],
			PositionDistribution: dist,
		})
		startIndex = ids[i-1]
	}
	return result
}
