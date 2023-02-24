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
	"bufio"
	"context"
	"fmt"
	"os"
	"sort"

	"go.chromium.org/luci/analysis/experiments/changepoint/analysis"
	"go.chromium.org/luci/analysis/experiments/changepoint/evaluation/generator"
)

func EvaluateSimulatedChangepoints(ctx context.Context, predictors map[string]analysis.PredictorFactory) error {
	scenarios := ChangepointScenarios()
	results, err := Evaluate(scenarios, predictors)
	if err != nil {
		return err
	}

	var predictorNames []string
	for key := range predictors {
		predictorNames = append(predictorNames, key)
	}
	sort.Slice(predictorNames, func(i, j int) bool {
		return predictorNames[i] < predictorNames[j]
	})
	for _, result := range results {
		if err := ExportResult(result, predictorNames); err != nil {
			return err
		}
	}
	return nil
}

func ExportResult(result EvaluationResult, predictorNames []string) error {
	for j, history := range result.PerHistory {
		writeFile, err := os.Create(fmt.Sprintf(`streaming_%s_%v.csv`, result.Scenario.Name, j))
		if err != nil {
			return err
		}
		defer writeFile.Close()

		// Buffer writes for performance, as the following method
		// makes a lot of small writes.
		w := bufio.NewWriter(writeFile)
		fmt.Fprintf(w, "Before Rate,%v", result.Scenario.Segments[0].FirstFailureRate)
		fmt.Fprintln(w)
		fmt.Fprintf(w, "Before Length,%v", result.Scenario.Segments[0].Size)
		fmt.Fprintln(w)
		if len(result.Scenario.Segments) > 1 {
			fmt.Fprintf(w, "After Rate,%v", result.Scenario.Segments[1].FirstFailureRate)
			fmt.Fprintln(w)
			fmt.Fprintf(w, "After Length,%v", result.Scenario.Segments[1].Size)
			fmt.Fprintln(w)
		}

		fmt.Fprintf(w, ",,")
		for _, key := range predictorNames {
			fmt.Fprintf(w, ",%s", key)
		}
		fmt.Fprintln(w)
		fmt.Fprintf(w, "Step,Failures,Total")
		for range predictorNames {
			fmt.Fprintf(w, ",Changepoint")
			fmt.Fprintf(w, ",Changepoint Min")
			fmt.Fprintf(w, ",Changepoint Max")
		}
		fmt.Fprintln(w)

		for i, step := range history.PerTimestep {
			fmt.Fprintf(w, "%v", i)
			fmt.Fprintf(w, ",%v", history.History.CommitPositions[i].HasUnexpectedCount)
			fmt.Fprintf(w, ",%v", history.History.CommitPositions[i].TotalCount)
			for _, key := range predictorNames {
				predictorResult := step[key]

				if len(predictorResult.Changepoints) == 0 {
					fmt.Fprintf(w, ",-")
					fmt.Fprintf(w, ",-")
					fmt.Fprintf(w, ",-")
				} else if len(predictorResult.Changepoints) == 1 {
					fmt.Fprintf(w, ",%v", predictorResult.Changepoints[0])
					fmt.Fprintf(w, ",%v", predictorResult.ChangepointUncertainty[0].Min)
					fmt.Fprintf(w, ",%v", predictorResult.ChangepointUncertainty[0].Max)
				} else {
					fmt.Fprintf(w, ",***")
					fmt.Fprintf(w, ",***")
					fmt.Fprintf(w, ",***")
				}
			}
			fmt.Fprintln(w)
		}
		w.Flush()
	}
	return nil
}

func ChangepointScenarios() []generator.Scenario {
	var scenarios []generator.Scenario

	type rateChange struct {
		BeforeRate float64
		AfterRate  float64
	}
	rateChanges := []rateChange{{
		BeforeRate: 0.0,
		AfterRate:  1.0,
	}, {
		BeforeRate: 1.0,
		AfterRate:  0.0,
	}, {
		BeforeRate: 0.01,
		AfterRate:  0.15,
	}, {
		BeforeRate: 0.1,
		AfterRate:  0.9,
	}, {
		BeforeRate: 0.1,
		AfterRate:  0.5,
	}, {
		BeforeRate: 0.1,
		AfterRate:  0.2,
	}}

	for _, rc := range rateChanges {
		scenarios = append(scenarios, generator.Scenario{
			Name: fmt.Sprintf("%f-%f", rc.BeforeRate, rc.AfterRate),
			Segments: []generator.Segment{
				{
					Size:               100,
					FirstFailureRate:   rc.BeforeRate,
					FailureOnRetryRate: 1,
				},
				{
					Size:               128,
					FirstFailureRate:   rc.AfterRate,
					FailureOnRetryRate: 1,
				},
			},
			RetryOnFailureRate: 1.0,
		})
	}
	return scenarios
}
