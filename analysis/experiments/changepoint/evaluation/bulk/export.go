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
	"bufio"
	"context"
	"fmt"
	"math"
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

	writeFile, err := os.Create(`simulation.csv`)
	if err != nil {
		return err
	}
	defer writeFile.Close()

	const maxSegments = 2

	// Buffer writes for performance, as the following method
	// makes a lot of small writes.
	w := bufio.NewWriter(writeFile)
	fmt.Fprintf(w, ",")
	fmt.Fprintf(w, ",,")
	for _, key := range predictorNames {
		fmt.Fprintf(w, ",%s,,,,,", key)
		for i := 0; i < maxSegments; i++ {
			fmt.Fprintf(w, ",,,,,,")
		}
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "FirstFailureBeforeRate,FailureOnRetryBeforeRate")
	fmt.Fprintf(w, ",FirstFailureAfterRate,FailureOnRetryAfterRate")
	fmt.Fprintf(w, ",BeforeLength,AfterLength")
	for range predictorNames {
		fmt.Fprintf(w, ",Too Few Changepoints")
		fmt.Fprintf(w, ",Correct Changepoints")
		fmt.Fprintf(w, ",Too Many Changepoints")
		fmt.Fprintf(w, ",Changepoint Acc RMSE")
		fmt.Fprintf(w, ",Changepoint Range Acc")
		fmt.Fprintf(w, ",Changepoint Range Size")
		for i := 0; i < maxSegments; i++ {
			fmt.Fprintf(w, ",S%v Any Failure CE", i)
			fmt.Fprintf(w, ",S%v Any Failure Range Acc", i)
			fmt.Fprintf(w, ",S%v Any Failure Range Size", i)
			fmt.Fprintf(w, ",S%v Any Failure Est 1th", i)
			fmt.Fprintf(w, ",S%v Any Failure Est 50th", i)
			fmt.Fprintf(w, ",S%v Any Failure Est 99th", i)
			// fmt.Fprintf(w, ",S%v Failure After Retry Est 1th", i)
			// fmt.Fprintf(w, ",S%v Failure After Retry Est 99th", i)
			// fmt.Fprintf(w, ",S%v Failure After Retry CE", i)
		}
	}
	fmt.Fprintln(w)
	for _, result := range results {
		scenario := result.Scenario
		fmt.Fprintf(w, "%v", scenario.Segments[0].FirstFailureRate)
		fmt.Fprintf(w, ",%v", scenario.Segments[0].FailureOnRetryRate)
		if len(scenario.Segments) > 1 {
			fmt.Fprintf(w, ",%v", scenario.Segments[1].FirstFailureRate)
			fmt.Fprintf(w, ",%v", scenario.Segments[1].FailureOnRetryRate)
		} else {
			fmt.Fprintf(w, ",-")
			fmt.Fprintf(w, ",-")
		}
		fmt.Fprintf(w, ",%v", scenario.Segments[0].Size)
		if len(scenario.Segments) > 1 {
			fmt.Fprintf(w, ",%v", scenario.Segments[1].Size)
		} else {
			fmt.Fprintf(w, ",-")
		}
		for _, key := range predictorNames {
			predictorResult := result.PerPredictor[key]
			fmt.Fprintf(w, ",%.3f", predictorResult.TooFewChangepoints.Average())
			fmt.Fprintf(w, ",%.3f", predictorResult.CorrectChangepoints.Average())
			fmt.Fprintf(w, ",%.3f", predictorResult.TooManyChangepoints.Average())
			fmt.Fprintf(w, ",%.3f", math.Sqrt(predictorResult.ChangepointAccuracyMSE.Average()))
			fmt.Fprintf(w, ",%.3f", predictorResult.ChangepointRangeCorrect.Average())
			fmt.Fprintf(w, ",%.3f", predictorResult.ChangepointRangeSize.Average())
			for i := 0; i < maxSegments; i++ {
				if i >= len(scenario.Segments) {
					fmt.Fprintf(w, ",-")
					fmt.Fprintf(w, ",-")
					fmt.Fprintf(w, ",-")
					fmt.Fprintf(w, ",-")
					fmt.Fprintf(w, ",-")
					fmt.Fprintf(w, ",-")
					// fmt.Fprintf(w, ",-")
					// fmt.Fprintf(w, ",-")
					// fmt.Fprintf(w, ",-")
					continue
				}
				fmt.Fprintf(w, ",%.6f", predictorResult.AnyFailureCE[i].Average())
				fmt.Fprintf(w, ",%.6f", predictorResult.AnyFailureRangeCorrect[i].Average())
				fmt.Fprintf(w, ",%.6f", predictorResult.AnyFailureRangeSize[i].Average())
				fmt.Fprintf(w, ",%.6f", predictorResult.AnyFailureEstimates[i].Percentile(1))
				fmt.Fprintf(w, ",%.6f", predictorResult.AnyFailureEstimates[i].Percentile(50))
				fmt.Fprintf(w, ",%.6f", predictorResult.AnyFailureEstimates[i].Percentile(99))
			}
		}
		fmt.Fprintln(w)
	}
	w.Flush()
	return nil
}

func ChangepointScenarios() []generator.Scenario {
	var scenarios []generator.Scenario
	rates := []float64{0.0, 0.005, 0.01, 0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 0.97, 0.99, 1.0}
	for _, rate := range rates {
		scenarios = append(scenarios, generator.Scenario{
			Name: "",
			Segments: []generator.Segment{
				{
					Size:               1000,
					FirstFailureRate:   rate,
					FailureOnRetryRate: 1,
				},
			},
			RetryOnFailureRate: 1.0,
		})
	}

	type rateChange struct {
		FirstFailureBeforeRate   float64
		FirstFailureAfterRate    float64
		FailureOnRetryBeforeRate float64
		FailureOnRetryAfterRate  float64
		MaxWindowSize            int
	}
	rateChanges := []rateChange{{
		FirstFailureBeforeRate:   0.0,
		FirstFailureAfterRate:    1.0,
		FailureOnRetryBeforeRate: 1.0,
		FailureOnRetryAfterRate:  1.0,
		MaxWindowSize:            256,
	}, {
		FirstFailureBeforeRate:   1.0,
		FirstFailureAfterRate:    1.0,
		FailureOnRetryBeforeRate: 0.0,
		FailureOnRetryAfterRate:  1.0,
		MaxWindowSize:            256,
	}, {
		FirstFailureBeforeRate:   1.0,
		FirstFailureAfterRate:    0.0,
		FailureOnRetryBeforeRate: 1.0,
		FailureOnRetryAfterRate:  1.0,
		MaxWindowSize:            256,
	}, {
		FirstFailureBeforeRate:   1.0,
		FirstFailureAfterRate:    1.0,
		FailureOnRetryBeforeRate: 1.0,
		FailureOnRetryAfterRate:  0.0,
		MaxWindowSize:            256,
	}, {
		FirstFailureBeforeRate:   0.01,
		FirstFailureAfterRate:    0.15,
		FailureOnRetryBeforeRate: 1.0,
		FailureOnRetryAfterRate:  1.0,
		MaxWindowSize:            256,
	}, {
		FirstFailureBeforeRate:   0.1,
		FirstFailureAfterRate:    0.9,
		FailureOnRetryBeforeRate: 1.0,
		FailureOnRetryAfterRate:  1.0,
		MaxWindowSize:            256,
	}, {
		FirstFailureBeforeRate:   0.1,
		FirstFailureAfterRate:    0.5,
		FailureOnRetryBeforeRate: 1.0,
		FailureOnRetryAfterRate:  1.0,
		MaxWindowSize:            256,
	}, {
		FirstFailureBeforeRate:   0.1,
		FirstFailureAfterRate:    0.2,
		FailureOnRetryBeforeRate: 1.0,
		FailureOnRetryAfterRate:  1.0,
		MaxWindowSize:            1024,
	}, {
		FirstFailureBeforeRate:   0.1,
		FirstFailureAfterRate:    0.2,
		FailureOnRetryBeforeRate: 1.0,
		FailureOnRetryAfterRate:  0.5,
		MaxWindowSize:            1024,
	}}
	windowSizes := []int{1, 2, 4, 8, 16, 32, 64, 128, 256, 512, 1024}

	for _, rc := range rateChanges {
		for _, size := range windowSizes {
			if size > rc.MaxWindowSize {
				continue
			}
			startSize := 100
			if startSize < size {
				startSize = size
			}
			scenarios = append(scenarios, generator.Scenario{
				Name: fmt.Sprintf("%f,%f,%f,%f,%v", rc.FirstFailureBeforeRate, rc.FailureOnRetryBeforeRate, rc.FirstFailureAfterRate, rc.FailureOnRetryAfterRate, size),
				Segments: []generator.Segment{
					{
						Size:               startSize,
						FirstFailureRate:   rc.FirstFailureBeforeRate,
						FailureOnRetryRate: rc.FailureOnRetryBeforeRate,
					},
					{
						Size:               size,
						FirstFailureRate:   rc.FirstFailureAfterRate,
						FailureOnRetryRate: rc.FailureOnRetryAfterRate,
					},
				},
				RetryOnFailureRate: 1.0,
			})
		}
	}
	return scenarios
}
