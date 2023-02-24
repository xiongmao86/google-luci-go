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

package bulk

import (
	"runtime"

	"go.chromium.org/luci/analysis/experiments/changepoint/analysis"
	"go.chromium.org/luci/analysis/experiments/changepoint/evaluation"
	"go.chromium.org/luci/analysis/experiments/changepoint/evaluation/generator"
	"go.chromium.org/luci/common/sync/parallel"
)

type PerPredictorStatistics struct {
	// The proportion fo sequences in which the estimator
	// identified the too few changepoints.
	TooFewChangepoints evaluation.Average
	// The proportion of sequences in which the estimator
	// identified the correct number of changepoints.
	CorrectChangepoints evaluation.Average
	// The proportion of sequences in which the estimator
	// identified too many changepoints.
	TooManyChangepoints evaluation.Average

	// Mean squared error of detected position vs actual position.
	// This is calculated only where the correct number of changepoints is detected.
	ChangepointAccuracyMSE evaluation.Average

	// The proportion of changepoint confidence intervals
	// which contain the true changepoint.
	ChangepointRangeCorrect evaluation.Average
	ChangepointRangeSize    evaluation.Average

	// The cross-entropy between the predicted segment probability of the verdict
	// having any failure, and the ground truth probability.
	// This is calculated only where the correct number of changepoints is detected.
	AnyFailureCE []evaluation.Average
	// The estimate of the probability of the verdict having any failure.
	AnyFailureEstimates []evaluation.Distribution

	// Whether the "any failure rate" confidence interval for the segment contains the
	// true value.
	AnyFailureRangeCorrect []evaluation.Average
	// The size of the convidence interval for the "any failure rate" of the segment.
	AnyFailureRangeSize []evaluation.Average

	// The cross-entropy between the predicted segment probability of the verdict having only
	// failures after retry of a failure, and the ground truth probability.
	// This is calculated only where the correct number of changepoints is detected.
	FailureAfterRetryCE []evaluation.Average
	// The estimate of the probability of the verdict having only failures after
	// retry of a failure.
	FailureAfterRetryEstimates []evaluation.Distribution
}

type PredictorTimestep struct {
	Predictor string
	Timestep  int
}

type EvaluationResult struct {
	Scenario     generator.Scenario
	PerPredictor map[string]PerPredictorStatistics
}

func Evaluate(scenarios []generator.Scenario, predictors map[string]analysis.PredictorFactory) ([]EvaluationResult, error) {
	batches := evaluation.DefineBatches(len(scenarios), 1)

	perScenarioResults := make([]EvaluationResult, len(scenarios))

	cpuCount := runtime.NumCPU()
	err := parallel.WorkPool(cpuCount, func(c chan<- func() error) {
		for _, batch := range batches {
			// Assign to local variable to ensure currrent value
			// captured in function closure below.
			batch := batch
			c <- func() error {
				results, err := EvaluateBatch(scenarios[batch.StartIndex:batch.EndIndex], predictors)
				if err != nil {
					return err
				}
				for i := range results {
					perScenarioResults[batch.StartIndex+i] = results[i]
				}
				return nil
			}
		}
	})
	if err != nil {
		return nil, err
	}

	return perScenarioResults, nil
}

func EvaluateBatch(scenarios []generator.Scenario, predictorFactories map[string]analysis.PredictorFactory) ([]EvaluationResult, error) {
	predictors := make(map[string]analysis.Predictor)
	for key, p := range predictorFactories {
		predictors[key] = p.Instantiate()
	}

	var results []EvaluationResult
	for _, scenario := range scenarios {
		result := EvaluateOne(scenario, predictors)
		results = append(results, result)
	}
	return results, nil
}

func EvaluateOne(scenario generator.Scenario, predictors map[string]analysis.Predictor) EvaluationResult {
	var result EvaluationResult
	result.Scenario = scenario

	perPredictorStats := make(map[string]PerPredictorStatistics)

	for i := 0; i < 1000; i++ {
		history := scenario.Generate(i)

		for key, predictor := range predictors {
			prediction := predictor.Predict(history.CommitPositions)
			stats, ok := perPredictorStats[key]
			if !ok {
				stats.AnyFailureCE = make([]evaluation.Average, len(scenario.Segments))
				stats.AnyFailureEstimates = make([]evaluation.Distribution, len(scenario.Segments))
				stats.AnyFailureRangeCorrect = make([]evaluation.Average, len(scenario.Segments))
				stats.AnyFailureRangeSize = make([]evaluation.Average, len(scenario.Segments))
				stats.FailureAfterRetryCE = make([]evaluation.Average, len(scenario.Segments))
				stats.FailureAfterRetryEstimates = make([]evaluation.Distribution, len(scenario.Segments))
			}

			actualChangepoints := len(scenario.Segments) - 1
			hasCorrectNumberOfChangepoints := len(prediction.Changepoints) == actualChangepoints

			if len(prediction.Changepoints) < actualChangepoints {
				stats.TooFewChangepoints = stats.TooFewChangepoints.Add(1.0)
			} else {
				stats.TooFewChangepoints = stats.TooFewChangepoints.Add(0.0)
			}

			if hasCorrectNumberOfChangepoints {
				stats.CorrectChangepoints = stats.CorrectChangepoints.Add(1.0)
			} else {
				stats.CorrectChangepoints = stats.CorrectChangepoints.Add(0.0)
			}

			if len(prediction.Changepoints) > actualChangepoints {
				stats.TooManyChangepoints = stats.TooManyChangepoints.Add(1.0)
			} else {
				stats.TooManyChangepoints = stats.TooManyChangepoints.Add(0.0)
			}

			if hasCorrectNumberOfChangepoints {
				lastChangepoint := 0
				actualPosition := 0
				for i, segment := range scenario.Segments {
					actualPosition += segment.Size

					estimate := prediction.ByTimestep[lastChangepoint]
					stats.AnyFailureCE[i] = stats.AnyFailureCE[i].Add(evaluation.CrossEntropy(segment.FirstFailureRate, estimate.Overall))
					stats.AnyFailureEstimates[i] = stats.AnyFailureEstimates[i].Add(estimate.Overall)

					if estimate.OverallUncertainty.MinRate <= segment.FirstFailureRate && segment.FirstFailureRate <= estimate.OverallUncertainty.MaxRate {
						stats.AnyFailureRangeCorrect[i] = stats.AnyFailureRangeCorrect[i].Add(1.0)
					} else {
						stats.AnyFailureRangeCorrect[i] = stats.AnyFailureRangeCorrect[i].Add(0.0)
					}
					stats.AnyFailureRangeSize[i] = stats.AnyFailureRangeSize[i].Add(estimate.OverallUncertainty.MaxRate - estimate.OverallUncertainty.MinRate)

					stats.FailureAfterRetryCE[i] = stats.FailureAfterRetryCE[i].Add(evaluation.CrossEntropy(segment.FailureOnRetryRate, estimate.FailureAfterRetryRate))
					stats.FailureAfterRetryEstimates[i] = stats.FailureAfterRetryEstimates[i].Add(estimate.FailureAfterRetryRate)

					if i < actualChangepoints {
						lastChangepoint = prediction.Changepoints[i]
						// Add the squared error for each.
						delta := (lastChangepoint - actualPosition)
						stats.ChangepointAccuracyMSE = stats.ChangepointAccuracyMSE.Add(float64(delta * delta))

						changepointRange := prediction.ChangepointUncertainty[i]
						if changepointRange.Min <= actualPosition && actualPosition <= changepointRange.Max {
							stats.ChangepointRangeCorrect = stats.ChangepointRangeCorrect.Add(1.0)
						} else {
							stats.ChangepointRangeCorrect = stats.ChangepointRangeCorrect.Add(0.0)
						}
						stats.ChangepointRangeSize = stats.ChangepointRangeSize.Add(float64(changepointRange.Max - changepointRange.Min + 1))
					}
				}
			}

			perPredictorStats[key] = stats
		}
	}
	result.PerPredictor = perPredictorStats
	return result
}
