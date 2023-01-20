// Copyright 2019 The LUCI Authors.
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

package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"sort"

	"go.chromium.org/luci/analysis/experiments/changepoint/analysis"
	"go.chromium.org/luci/analysis/experiments/changepoint/evaluation"
	"go.chromium.org/luci/analysis/experiments/changepoint/testhistory"
)

func main() {
	ctx := context.Background()
	err := Run(ctx)
	if err != nil {
		log.Fatalf("Error running experiments: %s", err)
		os.Exit(1)
	}
}

func FindHistory(histories []testhistory.TestHistory, testID, variantHash string) *testhistory.TestHistory {
	var history testhistory.TestHistory
	for _, h := range histories {
		if h.TestID == testID && h.VariantHash == variantHash {
			history = h
			return &history
		}
	}
	return nil
}

func IndividualAnalysis(history testhistory.TestHistory, fileName string) error {
	cps := history.CommitPositions

	training, _, _ := evaluation.SplitHistory(cps)

	err := ExportAnalysis(history, fileName, training)
	if err != nil {
		return err
	}

	return nil
}

func ExportAnalysis(history testhistory.TestHistory, fileName string, cps []testhistory.CommitPosition) error {
	a := analysis.HMM{
		LowerProb:             0.4,
		UpperProb:             0.2,
		TransitionProbability: 0.01,
	}
	mostLikelyPath := a.Instantiate().MostLikelyPath(cps)
	posteriors := a.Posteriors(cps)

	reasonCount := len(cps[0].Verdicts[0].ReasonPresence)

	igBinaryAnalysis := analysis.InformationGainPredictor{
		Measure:           analysis.MeasureFailureRate,
		ChangepointCost:   3.0,
		EstimationOptions: analysis.EstimationOptions{Alpha: 0.5, Beta: 0.5},
	}
	igBinaryPredictions := igBinaryAnalysis.Predict(cps, 6)
	igBinarySegments := analysis.IdentifySegments(cps, igBinaryPredictions.Changepoints)

	igMultiBinaryAnalysis := analysis.InformationGainPredictor{
		Measure:           analysis.MeasurePerFailureReason,
		ChangepointCost:   3.0,
		EstimationOptions: analysis.EstimationOptions{Alpha: 0.5, Beta: 0.5},
	}
	igMultiBinaryPredictions := igMultiBinaryAnalysis.Predict(cps, 6)
	igMultiBinarySegments := analysis.IdentifySegments(cps, igMultiBinaryPredictions.Changepoints)

	writeFile, err := os.Create(fileName + `.csv`)
	if err != nil {
		return err
	}
	defer writeFile.Close()

	hmmStates := analysis.HMMStates()

	// Buffer writes for performance, as the following method
	// makes a lot of small writes.
	w := bufio.NewWriter(writeFile)
	fmt.Fprintf(w, "TestID,%s\n", history.TestID)
	fmt.Fprintf(w, "VariantHash,%s\n", history.VariantHash)
	fmt.Fprintf(w, "Ref,%s\n", history.Ref)
	fmt.Fprintf(w, "Host,%s\n", history.Host)
	fmt.Fprintf(w, "GitProject,%s\n", history.Project)
	fmt.Fprintln(w)
	fmt.Fprintf(w, "Commit Position,Passes,Fails,Total")
	for i := 0; i < reasonCount; i++ {
		fmt.Fprintf(w, ",Reason %v", i+1)
	}
	fmt.Fprintf(w, ",Binary ID3 Segment Number,Binary ID3 Est")
	fmt.Fprintf(w, ",MultiB ID3 Segment Number,MultiB ID3 Est")
	fmt.Fprintf(w, ",HMM Most Likely Path")
	for _, state := range hmmStates {
		fmt.Fprintf(w, ",P(X=%.3f)", state)
	}
	fmt.Fprintln(w)

	for t, cp := range cps {
		reasonCounts := make([]int, reasonCount)
		for _, v := range cp.Verdicts {
			for i, present := range v.ReasonPresence {
				if present {
					reasonCounts[i]++
				}
			}
		}

		igBinarySegmentIndex := segmentIndex(igBinarySegments, t)
		igBinarySegment := igBinarySegments[igBinarySegmentIndex]
		igBinaryEst := float64(igBinarySegment.Fails) / float64(igBinarySegment.Total)

		igMultiBSegmentIndex := segmentIndex(igMultiBinarySegments, t)
		igMultiBSegment := igMultiBinarySegments[igMultiBSegmentIndex]
		igMultiBEst := float64(igMultiBSegment.Fails) / float64(igMultiBSegment.Total)

		mlp := hmmStates[mostLikelyPath[t]]
		fmt.Fprintf(w, "%v,%v,%v,%v", cp.Position, cp.TotalCount-cp.HasUnexpectedCount, cp.HasUnexpectedCount, cp.TotalCount)
		for i := 0; i < reasonCount; i++ {
			fmt.Fprintf(w, ",%v", reasonCounts[i])
		}
		fmt.Fprintf(w, ",%v,%.3f", igBinarySegmentIndex+1, igBinaryEst)
		fmt.Fprintf(w, ",%v,%.3f", igMultiBSegmentIndex+1, igMultiBEst)
		fmt.Fprintf(w, ",%.3f", mlp)
		for i := range hmmStates {
			fmt.Fprintf(w, ",%f", posteriors[i][t])
		}
		fmt.Fprintln(w)
	}
	w.Flush()
	return nil
}

func segmentIndex(segments []analysis.Segment, index int) int {
	segmentIndex := -1
	for i, s := range segments {
		if s.StartIndex <= index && index <= s.EndIndex {
			segmentIndex = i
		}
	}
	return segmentIndex
}

func Run(ctx context.Context) error {
	log.Printf("Running\n")
	histories, err := testhistory.FetchTestHistories(ctx)
	if err != nil {
		return err
	}
	log.Printf("Got %v histories\n", len(histories))

	predictors := Predictors()
	results, err := evaluation.Evaluate(predictors, histories)
	if err != nil {
		return err
	}

	keys := make([]evaluation.Key, 0, len(results.Performance))
	for key := range results.Performance {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		return (keys[i].Measurement < keys[j].Measurement) ||
			(keys[i].Measurement == keys[j].Measurement && keys[i].Estimator < keys[j].Estimator)
	})
	for _, key := range keys {
		stat := results.Performance[key]
		log.Printf("%35s %40s: %4f", key.Estimator, key.Measurement, stat.Average())
	}

	sortKey := evaluation.Key{
		Estimator:   "Changepoint- 3-0.500-Binary", //"HMM-0.500",
		Measurement: "Internal/Overall/CrossEntropy",
	}
	comparatorKey := evaluation.Key{
		Estimator:   "Changepoint- 3-0.500-MultiB",
		Measurement: "Internal/Overall/CrossEntropy",
	}
	sortedResults := make([]evaluation.HistoryResult, len(results.PerHistory))
	copy(sortedResults, results.PerHistory)

	sort.Slice(sortedResults, func(i, j int) bool {
		scoreI := sortedResults[i].Performance[sortKey].Average() - sortedResults[i].Performance[comparatorKey].Average()
		scoreJ := sortedResults[j].Performance[sortKey].Average() - sortedResults[j].Performance[comparatorKey].Average()
		return scoreI > scoreJ
	})

	log.Printf("\n")
	log.Printf("Worst performing test variants for %v (vs %v)\n", sortKey.Estimator, comparatorKey.Estimator)
	for i := 0; i < 10; i++ {
		history := sortedResults[i].History
		performance := sortedResults[i].Performance
		log.Printf("TestID: %s VariantHash: %s : A: %v vs B: %v", history.TestID, history.VariantHash, performance[sortKey].Average(), performance[comparatorKey].Average())

		// testId := "ninja://chrome/test:browser_tests/NetworkContextConfigurationBrowserTest.ThirdPartyCookiesBlocked/OnDiskAppWithIncognitoProfile.1"
		// variantHash := "7aedd5fbb602ea63"
		// history := FindHistory(histories, testId, variantHash)
		// if history == nil {
		// 	return errors.New("could not find desired history")
		// }
		err = IndividualAnalysis(history, fmt.Sprintf("analysis_%v", i))
		if err != nil {
			return err
		}
	}

	return nil
}

func Predictors() map[string]analysis.PredictorFactory {
	results := make(map[string]analysis.PredictorFactory)
	values := []int{0, 1, 2, 3, 5, 15} //, 40, 99
	betas := []float64{0.5}
	for _, value := range values {
		for _, beta := range betas {
			results[fmt.Sprintf("Changepoint-%2d-%.3f-Binary", value, beta)] = analysis.InformationGainPredictor{
				ChangepointCost: float64(value),
				Measure:         analysis.MeasureFailureRate,
				EstimationOptions: analysis.EstimationOptions{
					Alpha: beta,
					Beta:  beta,
				},
			}
			results[fmt.Sprintf("Changepoint-%2d-%.3f-MultiB", value, beta)] = analysis.InformationGainPredictor{
				ChangepointCost: float64(value),
				Measure:         analysis.MeasurePerFailureReason,
				EstimationOptions: analysis.EstimationOptions{
					Alpha: beta,
					Beta:  beta,
				},
			}
			results[fmt.Sprintf("Changepoint-%2d-%.3f-Catego", value, beta)] = analysis.InformationGainPredictor{
				ChangepointCost: float64(value),
				Measure:         analysis.MeasurePrimaryFailureReason,
				EstimationOptions: analysis.EstimationOptions{
					Alpha: beta,
					Beta:  beta,
				},
			}
		}
	}

	results["HMM-0.500"] = analysis.HMMEstimator{
		HMM: analysis.HMM{
			TransitionProbability: 0.01,
			LowerProb:             0.3,
			UpperProb:             0.1,
		},
		EstimationOptions: analysis.EstimationOptions{
			Alpha: 0.500,
			Beta:  0.500,
		},
		UseChangepoints: true,
	}
	results["HMM-0.500-ULT1"] = analysis.HMMEstimator{
		HMM: analysis.HMM{
			UseRealLikelihoods:    true,
			TransitionProbability: 0.001,
			LowerProb:             0.3,
			UpperProb:             0.1,
		},
		EstimationOptions: analysis.EstimationOptions{
			Alpha: 0.500,
			Beta:  0.500,
		},
		UseChangepoints: true,
	}
	results["HMM-0.500-ULT2"] = analysis.HMMEstimator{
		HMM: analysis.HMM{
			UseRealLikelihoods:    true,
			TransitionProbability: 0.0001,
			LowerProb:             0.3,
			UpperProb:             0.1,
		},
		EstimationOptions: analysis.EstimationOptions{
			Alpha: 0.500,
			Beta:  0.500,
		},
		UseChangepoints: true,
	}
	results["HMM-0.500-ULT3"] = analysis.HMMEstimator{
		HMM: analysis.HMM{
			UseRealLikelihoods:    true,
			TransitionProbability: 0.000001,
			LowerProb:             0.3,
			UpperProb:             0.1,
		},
		EstimationOptions: analysis.EstimationOptions{
			Alpha: 0.500,
			Beta:  0.500,
		},
		UseChangepoints: true,
	}
	results["HMM-ViterbiPath"] = analysis.HMMEstimator{
		HMM: analysis.HMM{
			LowerProb:             0.3,
			UpperProb:             0.1,
			TransitionProbability: 0.01,
		},
	}
	results["HMM-AvgPosteriors"] = analysis.HMMEstimator{
		HMM: analysis.HMM{
			LowerProb:             0.3,
			UpperProb:             0.1,
			TransitionProbability: 0.01,
		},
		UseAvgPosteriors: true,
	}
	results["HMM-MedianPosteriors"] = analysis.HMMEstimator{
		HMM: analysis.HMM{
			LowerProb:             0.3,
			UpperProb:             0.1,
			TransitionProbability: 0.01,
		},
		UseMedianPosteriors: true,
	}

	windowSizes := []int{10, 100}
	for _, size := range windowSizes {
		for _, value := range betas {
			results[fmt.Sprintf("MovingAvg-%3d-%.3f", size, value)] = analysis.MovingAveragePredictor{
				WindowSize: size,
				EstimationOptions: analysis.EstimationOptions{
					Alpha: value,
					Beta:  value,
				},
			}
		}
	}
	return results
}
