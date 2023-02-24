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

package streaming

import (
	"runtime"

	"go.chromium.org/luci/analysis/experiments/changepoint/analysis"
	"go.chromium.org/luci/analysis/experiments/changepoint/evaluation"
	"go.chromium.org/luci/analysis/experiments/changepoint/evaluation/generator"
	"go.chromium.org/luci/analysis/experiments/changepoint/testhistory"
	"go.chromium.org/luci/common/sync/parallel"
)

type PerPredictorStatistics struct {
	// The position of the detected changepoints (if any).
	Changepoints           []int
	ChangepointUncertainty []analysis.Range
}

type HistoryResults struct {
	History     testhistory.TestHistory
	PerTimestep []map[string]PerPredictorStatistics
}

type EvaluationResult struct {
	Scenario   generator.Scenario
	PerHistory []HistoryResults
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

	for i := 0; i < 10; i++ {
		history := scenario.Generate(i)

		var historyResult HistoryResults
		historyResult.History = history

		var timestepResults []map[string]PerPredictorStatistics

		for j := 1; j < len(history.CommitPositions); j++ {
			perPredictorStats := make(map[string]PerPredictorStatistics)
			for key, predictor := range predictors {
				prediction := predictor.Predict(history.CommitPositions[:j])
				stats := perPredictorStats[key]

				stats.Changepoints = prediction.Changepoints
				stats.ChangepointUncertainty = prediction.ChangepointUncertainty

				perPredictorStats[key] = stats
			}
			timestepResults = append(timestepResults, perPredictorStats)
		}

		historyResult.PerTimestep = timestepResults
		result.PerHistory = append(result.PerHistory, historyResult)
	}
	return result
}
