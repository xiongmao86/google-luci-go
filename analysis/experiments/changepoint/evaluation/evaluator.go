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
	"sort"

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
	Performance map[Key]Statistic
}

func Evaluate(predictors map[string]analysis.PredictorFactory, histories []testhistory.TestHistory) (EvaluationResult, error) {
	batches := defineBatches(len(histories))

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

	aggregatePerformaance := make(map[Key]Statistic)
	for _, result := range perHistoryResults {
		for key, value := range result.Performance {
			aggregatePerformaance[key] = aggregatePerformaance[key].Combine(value)
		}
	}
	result.Performance = aggregatePerformaance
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
	Performance map[Key]Statistic
}

func EvaluateSingle(predictors map[string]analysis.Predictor, history testhistory.TestHistory) HistoryResult {
	training, validationInternal, validationFuture := SplitHistory(history.CommitPositions)

	topReasons := TopReasons(training, 5)
	reasonCount := len(topReasons) + 1
	AssignReasonIndexes(training, topReasons)
	AssignReasonIndexes(validationInternal, topReasons)
	AssignReasonIndexes(validationFuture, topReasons)

	var result HistoryResult
	result.History = history
	result.Performance = make(map[Key]Statistic)

	actualFuture := analysis.NewGroundTruthEstimator(reasonCount)
	actualFuture.AddSamples(validationFuture)

	for key, predictor := range predictors {
		prediction := predictor.Predict(training, reasonCount)

		// Cross-Entropy of predictions about the test results that are within
		// the commit position range of the training data.
		var (
			internalOverallCrossEntropy       Statistic
			internalPerReasonCrossEntropy     Statistic
			internalPrimaryReasonCrossEntropy Statistic
		)

		// The training index that occured immediately prior to the validation datapoint.
		trainingIndex := 0

		actual := analysis.NewGroundTruthEstimator(reasonCount)

		for _, cp := range validationInternal {
			for (trainingIndex+1) < len(training) && training[trainingIndex+1].Position < cp.Position {
				trainingIndex++
			}
			actual.Reset()
			actual.AddSample(cp)

			prediction := prediction.ByTimestep[trainingIndex]
			score := score(actual.Estimate(), prediction)

			internalOverallCrossEntropy = internalOverallCrossEntropy.Add(score.Overall)
			if score.HasPerReason {
				internalPerReasonCrossEntropy = internalPerReasonCrossEntropy.Add(score.PerReason)
			}
			if score.HasPrimaryReason {
				internalPrimaryReasonCrossEntropy = internalPrimaryReasonCrossEntropy.Add(score.PrimaryReason)
			}
		}

		internalOverallCEKey := Key{
			Estimator:   key,
			Measurement: "Internal/Overall/CrossEntropy",
		}
		result.Performance[internalOverallCEKey] = internalOverallCrossEntropy
		internalPerReasonCEKey := Key{
			Estimator:   key,
			Measurement: "Internal/PerReason/CrossEntropy",
		}
		result.Performance[internalPerReasonCEKey] = internalPerReasonCrossEntropy
		internalPrimaryReasonCEKey := Key{
			Estimator:   key,
			Measurement: "Internal/PrimaryReason/CrossEntropy",
		}
		result.Performance[internalPrimaryReasonCEKey] = internalPrimaryReasonCrossEntropy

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
		result.Performance[complexityKey] = Statistic{}.Add(numChangepoints)
	}

	// The "oracle" knows the future as so represents the best possible prediction.
	estimationOptions := analysis.EstimationOptions{Alpha: 0.1, Beta: 0.1}
	oracleEstimator := analysis.NewEstimator(estimationOptions, reasonCount)
	oracleEstimator.AddSamples(validationFuture)
	score := score(actualFuture.Estimate(), oracleEstimator.Estimate())

	reportFuturePerformance(result.Performance, "Oracle", score)
	return result
}

func reportFuturePerformance(performance map[Key]Statistic, estimator string, score Score) {
	futureOverallCEKey := Key{
		Estimator:   estimator,
		Measurement: "Future/Overall/CrossEntropy",
	}
	performance[futureOverallCEKey] = Statistic{}.Add(score.Overall)
	if score.HasPerReason {
		futurePerReasonCEKey := Key{
			Estimator:   estimator,
			Measurement: "Future/PerReason/CrossEntropy",
		}
		performance[futurePerReasonCEKey] = Statistic{}.Add(score.PerReason)
	}
	if score.HasPrimaryReason {
		futurePrimaryReasonCEKey := Key{
			Estimator:   estimator,
			Measurement: "Future/PrimaryReason/CrossEntropy",
		}
		performance[futurePrimaryReasonCEKey] = Statistic{}.Add(score.PrimaryReason)
	}
}

type batch struct {
	// Inclusive lower bound of indicies included in the batch.
	StartIndex int
	// Exclusive upper bound of indicies included in the batch.
	EndIndex int
}

func defineBatches(itemCount int) []batch {
	const batchSize = 1000

	var results []batch
	batchCount := (itemCount + (batchSize - 1)) / batchSize
	for i := 0; i < batchCount; i++ {
		start := i * batchSize     // inclusive
		end := (i + 1) * batchSize // exclusive
		if end > itemCount {
			end = itemCount
		}
		results = append(results, batch{StartIndex: start, EndIndex: end})
	}
	return results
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

	// Whether there were any per-reason predictions made.
	HasPerReason bool

	// The summed cross-entropy of the per-reason predictions.
	PerReason float64

	HasPrimaryReason bool

	// The cross-entropy of the primary reason prediction.
	PrimaryReason float64
}

func score(actual analysis.Estimate, prediction analysis.Estimate) Score {
	var result Score
	result.Overall = crossEntropy(actual.Overall, prediction.Overall)
	if prediction.PerReason != nil {
		result.HasPerReason = true
		result.PerReason = crossEntropyMany(actual.PerReason, prediction.PerReason)
	}
	if prediction.PrimaryReason != nil {
		result.HasPrimaryReason = true
		result.PrimaryReason = crossEntropyMulti(actual.PrimaryReason, prediction.PrimaryReason)
	}
	return result
}

// crossEntropy returns the average number of bits needed to encode a result
// from a Bernoulli distribution with p = actualProportion, using a coding
// scheme optimised for an estimated distribution with p = predictedProportion.
//
// The predictedProportion must be between 0.0 and 1.0 (and not 0.0, or 1.0
// as if the actualProportion differs and contains a 1 or 0 (whatever is
// assumed to be the impossible result), an infinite number of bits is
// required to encode that unexpected value.
func crossEntropy(actualProportion float64, predictedProportion float64) float64 {
	if predictedProportion <= 0.0 || predictedProportion >= 1.0 {
		panic("predicted proportion cannot be 0.0 or 1.0 as if the actual proportion differs, an infinite number of bits is needed to encode the result")
	}
	var result float64
	result -= actualProportion * math.Log2(predictedProportion)
	result -= (1.0 - actualProportion) * math.Log2(1.0-predictedProportion)
	return result
}

// crossEntropyMulti returns the average number of bits needed to encode a result
// from a Multinoulli distribution (categorical distribution) with event
// probabilities described by actualProportions, using a coding scheme
// optimised for an estimated Multinoulli distribution with event probabilities
// described by expectedProportions.
// The final event probability (needed to make the sum of event probabilities
// sum to 1.0), e.g. the probability the test has no failure whatsoever,
// should not be included; it will be calculated.
func crossEntropyMulti(actualProportions []float64, expectedProportions []float64) float64 {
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

// crossEntropyMany returns the average number of bits needed to encode results
// from a list of Bernoulli distributions, each described by p = actualProportions[i],
// using a coding scheme optimised for an estimated distribution with p=expectedProportions[i].
func crossEntropyMany(actualProportions []float64, expectedProportions []float64) float64 {
	if len(actualProportions) != len(expectedProportions) {
		panic("mismatched lengths")
	}
	var result float64
	for i := range actualProportions {
		result += crossEntropy(actualProportions[i], expectedProportions[i])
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

// TopReasons extracts the N top failure reasons for the given test history.
// Reasons are returned by frequency of occuring.
// Only the first failure reason for a verdict is considered.
func TopReasons(history []testhistory.CommitPosition, count int) []int64 {
	countByReason := make(map[int64]int)
	for _, cp := range history {
		for _, verdict := range cp.Verdicts {
			for _, reason := range verdict.FailureReasons {
				countByReason[reason] = countByReason[reason] + 1
			}
		}
	}
	type topReason struct {
		reason int64
		count  int
	}
	topReasons := make([]topReason, 0, len(countByReason))
	for reason, count := range countByReason {
		topReasons = append(topReasons, topReason{reason, count})
	}
	sort.Slice(topReasons, func(i, j int) bool {
		return topReasons[i].count > topReasons[j].count
	})
	result := make([]int64, 0, len(topReasons))
	for i, reason := range topReasons {
		if i == count {
			break
		}
		result = append(result, reason.reason)
	}
	return result
}

// AssignReasonIndexes sets the Verdict.FailureReasonIndexes
// for each verdict in the given history. Verdict.FailureReasonIndexes
// is set in 1:1 correspondance with verdict.FailureReasons,
// so that the indexes array contains the index in topReasons
// for the reason in FailureReasons. If the reason does not
// exist in topReasons, it is assigned the index len(topReasons),
// i.e. which can be treated as the index of the 'other' reason.
func AssignReasonIndexes(history []testhistory.CommitPosition, topReasons []int64) {
	reasonToIndex := make(map[int64]int)
	for i, reason := range topReasons {
		reasonToIndex[reason] = i
	}

	for _, cp := range history {
		for i, verdict := range cp.Verdicts {
			reasonPresence := make([]bool, len(topReasons)+1)
			firstReasonIndex := -1

			if verdict.UnexpectedResultCount > 0 {
				// Reasons are also reported for expectedly failed tests.
				// Ignore them.
				for i, reason := range verdict.FailureReasons {
					index, ok := reasonToIndex[reason]
					if !ok {
						index = len(topReasons)
					}
					reasonPresence[index] = true
					if i == 0 {
						firstReasonIndex = index
					}
				}
				// If some failures do not have reasons.
				if len(verdict.FailureReasons) < verdict.UnexpectedResultCount {
					// Set the "other failure reason" to true.
					reasonPresence[len(topReasons)] = true
					if firstReasonIndex == -1 {
						firstReasonIndex = len(topReasons)
					}
				}
			}

			cp.Verdicts[i].FailureReasonIndex = firstReasonIndex
			cp.Verdicts[i].ReasonPresence = reasonPresence
		}
	}
}
