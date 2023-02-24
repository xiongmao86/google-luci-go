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

package hardcoded

import (
	"go.chromium.org/luci/analysis/experiments/changepoint/analysis"
)

type ScenarioResults struct {
	Scenario     HardcodedScenario
	PerPredictor map[string]PerPredictorResults
}

type PerPredictorResults struct {
	ChangepointCount  int
	StartRateEstimate float64
	EndRateEstimate   float64
}

func Evaluate(scenarios []HardcodedScenario, predictorFactories map[string]analysis.PredictorFactory) []ScenarioResults {
	predictors := make(map[string]analysis.Predictor)
	for key, p := range predictorFactories {
		predictors[key] = p.Instantiate()
	}

	var result []ScenarioResults
	for _, scenario := range scenarios {
		result = append(result, EvaluateOne(scenario, predictors))
	}
	return result
}

func EvaluateOne(scenario HardcodedScenario, predictors map[string]analysis.Predictor) ScenarioResults {
	history := scenario.Generate()
	perPredictor := make(map[string]PerPredictorResults)
	for key, predictor := range predictors {
		prediction := predictor.Predict(history.CommitPositions)

		var result PerPredictorResults
		result.ChangepointCount = len(prediction.Changepoints)
		result.StartRateEstimate = prediction.ByTimestep[0].Overall
		result.EndRateEstimate = prediction.ByTimestep[len(prediction.ByTimestep)-1].Overall
		perPredictor[key] = result
	}
	var result ScenarioResults
	result.Scenario = scenario
	result.PerPredictor = perPredictor
	return result
}
