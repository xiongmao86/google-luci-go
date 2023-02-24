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
	"bufio"
	"context"
	"fmt"
	"os"
	"sort"

	"go.chromium.org/luci/analysis/experiments/changepoint/analysis"
)

func EvaluateHardcodedScenarios(ctx context.Context, predictors map[string]analysis.PredictorFactory) error {
	scenarios := HardcodedScenarios()
	results := Evaluate(scenarios, predictors)

	var predictorNames []string
	for key := range predictors {
		predictorNames = append(predictorNames, key)
	}
	sort.Slice(predictorNames, func(i, j int) bool {
		return predictorNames[i] < predictorNames[j]
	})

	writeFile, err := os.Create(`hardcoded.csv`)
	if err != nil {
		return err
	}
	defer writeFile.Close()

	// Buffer writes for performance, as the following method
	// makes a lot of small writes.
	w := bufio.NewWriter(writeFile)
	fmt.Fprintf(w, ",,")
	for _, key := range predictorNames {
		fmt.Fprintf(w, ",%s,,", key)
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "LeadingPasses,Sequence,TrailingPasses")
	for range predictorNames {
		fmt.Fprintf(w, ",Changepoint count")
		fmt.Fprintf(w, ",Before Rate")
		fmt.Fprintf(w, ",After Rate")
	}
	fmt.Fprintln(w)
	for _, result := range results {
		scenario := result.Scenario
		fmt.Fprintf(w, "%v", scenario.LeadingPasses)
		fmt.Fprintf(w, ",%s", scenario.Sequence)
		fmt.Fprintf(w, ",%v", scenario.TrailingPasses)

		for _, key := range predictorNames {
			predictorResult := result.PerPredictor[key]
			fmt.Fprintf(w, ",%v", predictorResult.ChangepointCount)
			fmt.Fprintf(w, ",%.4f", predictorResult.StartRateEstimate)
			fmt.Fprintf(w, ",%.4f", predictorResult.EndRateEstimate)
		}
		fmt.Fprintln(w)
	}
	w.Flush()
	return nil
}

func HardcodedScenarios() []HardcodedScenario {
	var results []HardcodedScenario
	sequences := []string{
		"F",
		"FF",
		"FPF",
		"FPPF",
		"FPFF",
		"FFPF",
		"FFFF",
		"FPPPF",
		"FPPFF",
		"FPFPF",
		"FPFFF",
		"FFPPF",
		"FFPFF",
		"FFFPF",
		"FFFFF",
		"FPPPPF",
		"FPFPFPF",
		"FPPPPPPF",
		"FPPPPPPPPF",
	}

	for _, sequence := range sequences {
		for i := 0; i < 5; i++ {
			var scenario HardcodedScenario
			scenario.LeadingPasses = 100
			scenario.Sequence = sequence
			scenario.TrailingPasses = i
			results = append(results, scenario)
		}
	}
	return results
}
