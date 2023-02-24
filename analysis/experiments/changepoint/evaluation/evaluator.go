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

package evaluation

import (
	"math"
	"runtime"

	"go.chromium.org/luci/analysis/experiments/changepoint/analysis"
	"go.chromium.org/luci/analysis/experiments/changepoint/testhistory"
	"go.chromium.org/luci/common/sync/parallel"
)

type EvaluationResult struct {
	// PerHistory contains performance of algorithms over each
	// individual test history.
	PerHistory []HistoryResult
	// Performance measures the aggregate performance of different
	// algorithms over the entire dataset.
	Performance map[Key]Average
}

func Evaluate(predictors map[string]analysis.PredictorFactory, histories []testhistory.TestHistory) (EvaluationResult, error) {
	batches := DefineBatches(len(histories), 100)

	perHistoryResults := make([]HistoryResult, len(histories))

	cpuCount := runtime.NumCPU()
	err := parallel.WorkPool(cpuCount, func(c chan<- func() error) {
		for _, batch := range batches {
			// Assign to local variable to ensure currrent value
			// captured in function closure below.
			batch := batch
			c <- func() error {
				results, err := EvaluateBatch(predictors, histories[batch.StartIndex:batch.EndIndex])
				if err != nil {
					return err
				}
				for i := range results {
					perHistoryResults[batch.StartIndex+i] = results[i]
				}
				return nil
			}
		}
	})
	if err != nil {
		return EvaluationResult{}, err
	}

	var result EvaluationResult
	result.PerHistory = perHistoryResults

	aggregatePerformance := make(map[Key]Average)
	for _, result := range perHistoryResults {
		for key, value := range result.Performance {
			aggregatePerformance[key] = aggregatePerformance[key].Combine(value)
		}
	}
	result.Performance = aggregatePerformance
	return result, nil
}

func EvaluateBatch(predictorFactories map[string]analysis.PredictorFactory, histories []testhistory.TestHistory) ([]HistoryResult, error) {
	predictors := make(map[string]analysis.Predictor)
	for key, factory := range predictorFactories {
		predictors[key] = factory.Instantiate()
	}

	results := make([]HistoryResult, 0, len(histories))
	for _, history := range histories {
		results = append(results, EvaluateSingle(predictors, history))
	}
	return results, nil
}

type HistoryResult struct {
	// The test history that was used for testing the predictors.
	History testhistory.TestHistory
	// The performance of the predictors on the history.
	Performance map[Key]Average
}

func EvaluateSingle(predictors map[string]analysis.Predictor, history testhistory.TestHistory) HistoryResult {
	training, validationInternal, validationFuture := SplitHistory(history.CommitPositions)

	var result HistoryResult
	result.History = history
	result.Performance = make(map[Key]Average)

	actualFuture := analysis.NewGroundTruthEstimator()
	actualFuture.AddSamples(validationFuture)

	for key, predictor := range predictors {
		prediction := predictor.Predict(training)

		// Cross-Entropy of predictions about the test results that are within
		// the commit position range of the training data.
		var (
			internalOverallCrossEntropy           Average
			internalVerdictCrossEntropy           Average
			internalFailureAfterRetryCrossEntropy Average
		)

		// The training index that occured immediately prior to the validation datapoint.
		trainingIndex := 0

		actual := analysis.NewGroundTruthEstimator()

		for _, cp := range validationInternal {
			for (trainingIndex+1) < len(training) && training[trainingIndex+1].Position < cp.Position {
				trainingIndex++
			}
			actual.Reset()
			actual.AddSample(cp)

			prediction := prediction.ByTimestep[trainingIndex]
			score := score(actual.Estimate(), prediction)

			internalOverallCrossEntropy = internalOverallCrossEntropy.Add(score.Overall)
			if score.HasPerVerdict {
				internalVerdictCrossEntropy = internalVerdictCrossEntropy.Add(score.PerVerdict)
			}
			if score.HasFailureAfterRetry {
				internalFailureAfterRetryCrossEntropy = internalFailureAfterRetryCrossEntropy.Add(score.FailureAfterRetry)
			}
		}

		internalOverallCEKey := Key{
			Estimator:   key,
			Measurement: "Internal/Overall/CrossEntropy",
		}
		result.Performance[internalOverallCEKey] = internalOverallCrossEntropy
		internalPerVerdictCEKey := Key{
			Estimator:   key,
			Measurement: "Internal/PerVerdict/CrossEntropy",
		}
		result.Performance[internalPerVerdictCEKey] = internalVerdictCrossEntropy
		internalFailureAfterRetryCEKey := Key{
			Estimator:   key,
			Measurement: "Internal/FailureAfterRetry/CrossEntropy",
		}
		result.Performance[internalFailureAfterRetryCEKey] = internalFailureAfterRetryCrossEntropy

		// Cross-Entropy of predictions about test results that are after
		// the training data.
		predictedFuture := prediction.ByTimestep[len(prediction.ByTimestep)-1]
		score := score(actualFuture.Estimate(), predictedFuture)

		reportFuturePerformance(result.Performance, key, score)

		complexityKey := Key{
			Estimator:   key,
			Measurement: "AvgChangepoints",
		}
		numChangepoints := math.NaN()
		if prediction.IsChangepointBased {
			numChangepoints = float64(len(prediction.Changepoints))
		}
		result.Performance[complexityKey] = Average{}.Add(numChangepoints)
	}

	// The "oracle" knows the future as so represents the best possible prediction.
	estimationOptions := analysis.EstimationOptions{Alpha: 0.1, Beta: 0.1}
	oracleEstimator := analysis.NewEstimator(estimationOptions)
	oracleEstimator.AddSamples(validationFuture)
	score := score(actualFuture.Estimate(), oracleEstimator.Estimate())

	reportFuturePerformance(result.Performance, "Oracle", score)
	return result
}

func reportFuturePerformance(performance map[Key]Average, estimator string, score Score) {
	futureOverallCEKey := Key{
		Estimator:   estimator,
		Measurement: "Future/Overall/CrossEntropy",
	}
	performance[futureOverallCEKey] = Average{}.Add(score.Overall)
	if score.HasPerVerdict {
		futurePerReasonCEKey := Key{
			Estimator:   estimator,
			Measurement: "Future/PerVerdict/CrossEntropy",
		}
		performance[futurePerReasonCEKey] = Average{}.Add(score.PerVerdict)
	}
	if score.HasFailureAfterRetry {
		futureFailureAfterRetryCEKey := Key{
			Estimator:   estimator,
			Measurement: "Future/FailureAfterRetry/CrossEntropy",
		}
		performance[futureFailureAfterRetryCEKey] = Average{}.Add(score.FailureAfterRetry)
	}
}

func Estimate(passes, total int) float64 {
	return (float64(passes)/float64(total))*0.999 + 0.0005
}

func CountPasses(cps []testhistory.CommitPosition) int {
	var result int
	for _, cp := range cps {
		result += cp.TotalCount - cp.HasUnexpectedCount
	}
	return result
}

func CountTotal(cps []testhistory.CommitPosition) int {
	var result int
	for _, cp := range cps {
		result += cp.TotalCount
	}
	return result
}

type Score struct {
	// The cross-entropy of the overall failure rate prediction.
	Overall float64

	// Whether there were any per-verdict predictions made.
	HasPerVerdict bool

	// The summed cross-entropy of the per-verdict predictions.
	PerVerdict float64

	HasFailureAfterRetry bool

	// The summed cross-entropy of the failure after retry predictions.
	FailureAfterRetry float64
}

func score(actual analysis.Estimate, prediction analysis.Estimate) Score {
	var result Score
	result.Overall = CrossEntropy(actual.Overall, prediction.Overall)
	if prediction.PerVerdict != nil {
		result.HasPerVerdict = true
		result.PerVerdict = CrossEntropyMulti(actual.PerVerdict, prediction.PerVerdict)
	}
	if !math.IsNaN(actual.FailureAfterRetryRate) && prediction.HasFailureAfterRetryRate {
		result.HasFailureAfterRetry = true
		result.FailureAfterRetry = CrossEntropy(actual.FailureAfterRetryRate, prediction.FailureAfterRetryRate)
	}
	return result
}

// CrossEntropy returns the average number of bits needed to encode a result
// from a Bernoulli distribution with p = actualProportion, using a coding
// scheme optimised for an estimated distribution with p = predictedProportion.
//
// The predictedProportion must be between 0.0 and 1.0 (and not 0.0, or 1.0
// as if the actualProportion differs and contains a 1 or 0 (whatever is
// assumed to be the impossible result), an infinite number of bits is
// required to encode that unexpected value.
func CrossEntropy(actualProportion float64, predictedProportion float64) float64 {
	if predictedProportion <= 0.0 || predictedProportion >= 1.0 {
		panic("predicted proportion cannot be 0.0 or 1.0 as if the actual proportion differs, an infinite number of bits is needed to encode the result")
	}
	var result float64
	result -= actualProportion * math.Log2(predictedProportion)
	result -= (1.0 - actualProportion) * math.Log2(1.0-predictedProportion)
	return result
}

// CrossEntropyMulti returns the average number of bits needed to encode a result
// from a Multinoulli distribution (categorical distribution) with event
// probabilities described by actualProportions, using a coding scheme
// optimised for an estimated Multinoulli distribution with event probabilities
// described by expectedProportions.
// The final event probability (needed to make the sum of event probabilities
// sum to 1.0), e.g. the probability the test has no failure whatsoever,
// should not be included; it will be calculated.
func CrossEntropyMulti(actualProportions []float64, expectedProportions []float64) float64 {
	if len(actualProportions) != len(expectedProportions) {
		panic("mismatched lengths")
	}
	var result float64
	actualResidualProportion := 1.0
	expectedResidualProportion := 1.0
	for i := range actualProportions {
		actualResidualProportion -= actualProportions[i]
		expectedResidualProportion -= expectedProportions[i]

		result -= actualProportions[i] * math.Log2(expectedProportions[i])
	}
	result -= actualResidualProportion * math.Log2(expectedResidualProportion)
	return result
}

// CrossEntropyMany returns the average number of bits needed to encode results
// from a list of Bernoulli distributions, each described by p = actualProportions[i],
// using a coding scheme optimised for an estimated distribution with p=expectedProportions[i].
func CrossEntropyMany(actualProportions []float64, expectedProportions []float64) float64 {
	if len(actualProportions) != len(expectedProportions) {
		panic("mismatched lengths")
	}
	var result float64
	for i := range actualProportions {
		result += CrossEntropy(actualProportions[i], expectedProportions[i])
	}
	return result
}

// SplitHistory splits a test history in a training set and a validation set.
// The validation set is further broken down into an internal validation set
// (for evaluating predictions over the same commit range as the training set)
// and a future validation set (for validating predictions about the future,
// after the training set).
func SplitHistory(history []testhistory.CommitPosition) (training, validationInternal, validationFuture []testhistory.CommitPosition) {
	trainingHistory := make([]testhistory.CommitPosition, 0, (len(history) * 2 / 3))
	validationHistory := make([]testhistory.CommitPosition, 0, (len(history) / 3))
	futureHistory := make([]testhistory.CommitPosition, 0, 10)

	for i, cp := range history {
		if i < len(history)-10 {
			// Two of every three commit positions are put in the training set.
			if i%3 <= 1 {
				trainingHistory = append(trainingHistory, cp)
			} else {
				validationHistory = append(validationHistory, cp)
			}
		} else {
			// Put the last 10 datapoints in a set for validating
			// predictions about future test results.
			futureHistory = append(futureHistory, cp)
		}
	}
	return trainingHistory, validationHistory, futureHistory
}
