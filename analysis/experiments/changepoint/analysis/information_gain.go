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
	MeasurePrimaryFailureReason
	MeasurePerFailureReason
)

type InformationGainPredictor struct {
	Measure           Measure
	ChangepointCost   float64
	EstimationOptions EstimationOptions
}

// Entropy returns the average number of bits needed to encode a pass/fail result
// coming from a distribution with the given probability of failing (or passing:
// the function behaves the same for for inputs p and 1-p).
// See:
// https://en.wikipedia.org/wiki/Entropy_(information_theory)
func Entropy(proportion float64) float64 {
	var result float64
	if proportion > 0 {
		result -= proportion * math.Log2(proportion)
	}
	inverseProportion := 1 - proportion
	if inverseProportion > 0 {
		result -= inverseProportion * math.Log2(inverseProportion)
	}
	return result
}

// Entropy returns the average number of bits needed to encode a pass/fail result,
// where the probability of the pass/fail result failing is given by:
// numerator/denominator.
func EntropyBinary(numerator, denominator int) float64 {
	if numerator > denominator {
		panic("numerator should be less than or equal to denominator")
	}
	return Entropy(float64(numerator) / float64(denominator))
}

// EntropyCategorical returns the average number of bits needed to record
// one of k categories, where each category has a probability described by
// (numerator[i] / denominator). The numerator of the last category is
// not specified, it is inferred as being denominator - (SUM of numerators).
func EntropyCategorical(numerators []int, denominator int) float64 {
	var result float64
	residualNumerator := denominator
	for _, numerator := range numerators {
		residualNumerator -= numerator
		if numerator > 0 {
			proportion := float64(numerator) / float64(denominator)
			result -= proportion * math.Log2(proportion)
		}
	}
	if residualNumerator < 0 {
		panic("categorical data numerators should not sum to more than denominator")
	}
	if residualNumerator > 0 {
		residualProportion := float64(residualNumerator) / float64(denominator)
		result -= residualProportion * math.Log2(float64(residualProportion))
	}
	return result
}

func EntropyManyBinary(numerators []int, denominator int) float64 {
	var result float64
	for _, numerator := range numerators {
		result += EntropyBinary(numerator, denominator)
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

func (p InformationGainPredictor) Predict(history []testhistory.CommitPosition, numReasons int) Prediction {
	changepoints := p.IdentifyChangepoints(history, numReasons)
	return PredictionsFromChangepoints(history, changepoints, p.EstimationOptions, numReasons)
}

func (a InformationGainPredictor) IdentifyChangepoints(history []testhistory.CommitPosition, numReasons int) []int {
	length := len(history)

	totalFails := 0
	totalRuns := 0
	var totalFailsByReason []int
	var totalFailsByPrimaryReason []int
	if a.Measure == MeasurePerFailureReason {
		totalFailsByReason = make([]int, numReasons)
	}
	if a.Measure == MeasurePrimaryFailureReason {
		totalFailsByPrimaryReason = make([]int, numReasons)
	}
	for _, cp := range history {
		totalFails += cp.HasUnexpectedCount
		totalRuns += cp.TotalCount

		switch a.Measure {
		case MeasurePerFailureReason:
			for _, v := range cp.Verdicts {
				for i, present := range v.ReasonPresence {
					if present {
						totalFailsByReason[i] += 1
					}
				}
			}
		case MeasurePrimaryFailureReason:
			for _, v := range cp.Verdicts {
				if v.FailureReasonIndex >= 0 {
					totalFailsByPrimaryReason[v.FailureReasonIndex] += 1
				}
			}
		}
	}

	var prioriEntropy float64
	switch a.Measure {
	case MeasureFailureRate:
		prioriEntropy = EntropyBinary(totalFails, totalRuns)
	case MeasurePerFailureReason:
		prioriEntropy = EntropyManyBinary(totalFailsByReason, totalRuns)
	case MeasurePrimaryFailureReason:
		prioriEntropy = EntropyCategorical(totalFailsByPrimaryReason, totalRuns)
	default:
		panic("unsupported measure")
	}

	// bestChangepoint represents the index of the best changepoint.
	// The changepoint is said to occur before the corresponding slice
	// element, so that results[:bestChangepoint] and results[bestChangepoint:]
	// represents the two distinct test history series divided by the changepoint.
	bestChangepoint := 0

	bestInformationGain := 0.0

	// leftFails stores the total number of fails in commitPositions[0...i-1 (inclusive)]
	leftFails := 0
	// leftRuns stores the total number of results in commitPositions[0...i-1 (inclusive)]
	leftRuns := 0
	var leftFailsByReason []int
	var leftFailsByPrimaryReason []int
	var rightFailsByReason []int
	var rightFailsByPrimaryReason []int

	if a.Measure == MeasurePerFailureReason {
		leftFailsByReason = make([]int, numReasons)
		rightFailsByReason = make([]int, numReasons)
	}
	if a.Measure == MeasurePrimaryFailureReason {
		leftFailsByPrimaryReason = make([]int, numReasons)
		rightFailsByPrimaryReason = make([]int, numReasons)
	}

	for i := 1; i < length; i++ {
		leftFails += history[i-1].HasUnexpectedCount
		leftRuns += history[i-1].TotalCount

		rightFails := totalFails - leftFails
		rightRuns := totalRuns - leftRuns

		var leftEntropy float64
		var rightEntropy float64
		switch a.Measure {
		case MeasureFailureRate:
			leftEntropy = EntropyBinary(leftFails, leftRuns)
			rightEntropy = EntropyBinary(rightFails, rightRuns)
		case MeasurePerFailureReason:
			for _, v := range history[i-1].Verdicts {
				for i, present := range v.ReasonPresence {
					if present {
						leftFailsByReason[i] += 1
					}
				}
			}
			for i := range leftFailsByReason {
				rightFailsByReason[i] = totalFailsByReason[i] - leftFailsByReason[i]
			}
			leftEntropy = EntropyManyBinary(leftFailsByReason, leftRuns)
			rightEntropy = EntropyManyBinary(rightFailsByReason, rightRuns)
		case MeasurePrimaryFailureReason:
			for _, v := range history[i-1].Verdicts {
				if v.FailureReasonIndex >= 0 {
					leftFailsByPrimaryReason[v.FailureReasonIndex] += 1
				}
			}
			for i := range leftFailsByPrimaryReason {
				rightFailsByPrimaryReason[i] = totalFailsByPrimaryReason[i] - leftFailsByPrimaryReason[i]
			}
			leftEntropy = EntropyCategorical(leftFailsByPrimaryReason, leftRuns)
			rightEntropy = EntropyCategorical(rightFailsByPrimaryReason, rightRuns)
		}

		// The number of bits of information required to encode whether a test
		// result passed or failed, knowing whether it was to the left or right
		// of the split point.
		conditionalEntropy := (float64(i)/float64(length))*leftEntropy + (float64(length-i)/float64(length))*rightEntropy

		// As commit position is a continuous threshold, implement an additional charge
		// for the number of possible thresholds we could have used.
		// See "Improved Use of Continuous Attributes in C4.5" by J. R. Quinlan.
		// https://arxiv.org/pdf/cs/9603103.pdf
		gainAdjustment := math.Log2(float64(length-1)) / float64(totalRuns)

		// Charge a further 6 bits of information for explanations that rely on
		// the failure rate changing, to capture the number of bits to encode
		// the new failure rate.
		gainAdjustment += a.ChangepointCost / float64(totalRuns)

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
	result := a.IdentifyChangepoints(history[:bestChangepoint], numReasons)
	result = append(result, bestChangepoint)
	rightChangepoints := a.IdentifyChangepoints(history[bestChangepoint:], numReasons)
	for _, changepoint := range rightChangepoints {
		// Adjust the offset of splitpoints in the right half,
		// from being relative to the start of the right half
		// to being relative to the start of the entire history.
		result = append(result, changepoint+bestChangepoint)
	}

	return result
}
