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

// The measure to maximise information gain over.
type Measure int

const (
	MeasureFailureRate Measure = iota
	MeasureVerdictRate
)

type InformationGainPredictor struct {
	Measure           Measure
	ChangepointCost   float64
	EstimationOptions EstimationOptions
}

const alpha = 0.0
const beta = 0.0

// Entropy returns the average number of bits needed to encode a pass/fail result,
// where the probability of the pass/fail result failing is given by:
// numerator/denominator.
// See:
// https://en.wikipedia.org/wiki/Entropy_(information_theory)
func EntropyBinary(denominator, numerator int) float64 {
	if numerator > denominator {
		panic("numerator should be less than or equal to denominator")
	}
	var result float64
	proportion := (float64(numerator) + alpha) / (float64(denominator) + alpha + beta)
	if proportion > 0 {
		result -= proportion * math.Log2(proportion)
	}
	inverseProportion := (float64(denominator-numerator) + beta) / (float64(denominator) + alpha + beta)
	if inverseProportion > 0 {
		result -= inverseProportion * math.Log2(inverseProportion)
	}
	return result
}

// EntropyCategorical returns the average number of bits needed to record
// one of k categories, where each category has a probability described by
// (numerator[i] / denominator). The numerator of the last category is
// not specified, it is inferred as being denominator - (SUM of numerators).
func EntropyCategorical(denominator int, numerators ...int) float64 {
	var result float64
	residualNumerator := denominator
	for _, numerator := range numerators {
		residualNumerator -= numerator
		if numerator > 0 {
			proportion := (float64(numerator) + (alpha / float64(len(numerators)))) / (float64(denominator) + alpha + beta)
			result -= proportion * math.Log2(proportion)
		}
	}
	if residualNumerator < 0 {
		panic("categorical data numerators should not sum to more than denominator")
	}
	if residualNumerator > 0 {
		residualProportion := (float64(residualNumerator) + beta) / (float64(denominator) + alpha + beta)
		result -= residualProportion * math.Log2(float64(residualProportion))
	}
	return result
}

type Segment struct {
	// Inclusve lower bound.
	StartIndex int
	// Inclusive upper bound.
	EndIndex int
	// The total number of failed verdicts in the segment.
	Fails int
	// The total number of results in the segment.
	Total int
}

func (p InformationGainPredictor) Instantiate() Predictor {
	return p
}

func (p InformationGainPredictor) Predict(history []testhistory.CommitPosition) Prediction {
	changepoints := p.IdentifyChangepoints(history)
	return PredictionsFromChangepoints(history, changepoints, p.EstimationOptions)
}

func (a InformationGainPredictor) IdentifyChangepoints(history []testhistory.CommitPosition) []int {
	length := len(history)

	totalUnexpected := 0
	totalFlaky := 0
	totalRuns := 0
	for _, cp := range history {
		for _, v := range cp.Verdicts {
			if v.UnexpectedResultCount > 0 && v.UnexpectedResultCount == v.ResultCount {
				totalUnexpected += 1
			}
			if v.UnexpectedResultCount > 0 && v.UnexpectedResultCount < v.ResultCount {
				totalFlaky += 1
			}
		}
		totalRuns += cp.TotalCount
	}

	var prioriEntropy float64
	switch a.Measure {
	case MeasureFailureRate:
		prioriEntropy = EntropyBinary(totalRuns, totalUnexpected+totalFlaky)
	case MeasureVerdictRate:
		prioriEntropy = EntropyCategorical(totalRuns, totalFlaky, totalUnexpected)
	default:
		panic("unsupported measure")
	}

	// bestChangepoint represents the index of the best changepoint.
	// The changepoint is said to occur before the corresponding slice
	// element, so that results[:bestChangepoint] and results[bestChangepoint:]
	// represents the two distinct test history series divided by the changepoint.
	bestChangepoint := 0

	bestInformationGain := 0.0

	// leftUnexpected stores the total number of unexpected verdicts in commitPositions[0...i-1 (inclusive)]
	leftUnexpected := 0
	// leftFlaky stores the total number of flaky verdicts in commitPositions[0...i-1 (inclusive)]
	leftFlaky := 0
	// leftRuns stores the total number of verdicts in commitPositions[0...i-1 (inclusive)]
	leftRuns := 0

	for i := 1; i < length; i++ {
		leftRuns += history[i-1].TotalCount

		anyUnexpected := 0
		for _, v := range history[i-1].Verdicts {
			if v.UnexpectedResultCount > 0 && v.UnexpectedResultCount == v.ResultCount {
				leftUnexpected += 1
				anyUnexpected++
			}
			if v.UnexpectedResultCount > 0 && v.UnexpectedResultCount < v.ResultCount {
				leftFlaky += 1
				anyUnexpected++
			}
		}
		// if anyUnexpected != history[i-1].HasUnexpectedCount {
		// 	panic("logic error")
		// }

		rightUnexpected := totalUnexpected - leftUnexpected
		rightFlaky := totalFlaky - leftFlaky
		rightRuns := totalRuns - leftRuns

		var leftEntropy float64
		var rightEntropy float64
		switch a.Measure {
		case MeasureFailureRate:
			leftEntropy = EntropyBinary(leftRuns, leftFlaky+leftUnexpected)
			rightEntropy = EntropyBinary(rightRuns, rightFlaky+rightUnexpected)
		case MeasureVerdictRate:
			leftEntropy = EntropyCategorical(leftRuns, leftFlaky, leftUnexpected)
			rightEntropy = EntropyCategorical(rightRuns, rightFlaky, rightUnexpected)
		}

		// The number of bits of information required to encode whether a test
		// result passed or failed, knowing whether it was to the left or right
		// of the split point.
		conditionalEntropy := (float64(i)/float64(length))*leftEntropy + (float64(length-i)/float64(length))*rightEntropy

		// As commit position is a continuous threshold, implement an additional charge
		// for the number of possible thresholds we could have used.
		// See "Improved Use of Continuous Attributes in C4.5" by J. R. Quinlan.
		// https://arxiv.org/pdf/cs/9603103.pdf
		// gainAdjustment := math.Log2(float64(length-1)) / float64(totalRuns)

		// Charge a further 6 bits of information for explanations that rely on
		// the failure rate changing, to capture the number of bits to encode
		// the new failure rate.
		gainAdjustment := a.ChangepointCost / float64(totalRuns)

		informationGain := prioriEntropy - conditionalEntropy - gainAdjustment
		if informationGain > bestInformationGain {
			bestChangepoint = i
			bestInformationGain = informationGain
		}
	}

	if bestChangepoint == 0 {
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
