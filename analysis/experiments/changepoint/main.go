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
	"go.chromium.org/luci/analysis/experiments/changepoint/evaluation/bulk"
	"go.chromium.org/luci/analysis/experiments/changepoint/evaluation/hardcoded"
	"go.chromium.org/luci/analysis/experiments/changepoint/evaluation/streaming"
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

	igBinaryAnalysis := analysis.InformationGainPredictor{
		Measure:           analysis.MeasureFailureRate,
		ChangepointCost:   3.0,
		EstimationOptions: analysis.EstimationOptions{Alpha: 0.5, Beta: 0.5},
	}
	igBinaryPredictions := igBinaryAnalysis.Predict(cps)
	igBinarySegments := analysis.IdentifySegments(cps, igBinaryPredictions.Changepoints)

	igMultiBinaryAnalysis := analysis.InformationGainPredictor{
		Measure:           analysis.MeasureVerdictRate,
		ChangepointCost:   3.0,
		EstimationOptions: analysis.EstimationOptions{Alpha: 0.5, Beta: 0.5},
	}
	igMultiPredictions := igMultiBinaryAnalysis.Predict(cps)
	igMultiSegments := analysis.IdentifySegments(cps, igMultiPredictions.Changepoints)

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
	fmt.Fprintf(w, ",Binary ID3 Segment Number,Binary ID3 Est")
	fmt.Fprintf(w, ",MultiB ID3 Segment Number,MultiB ID3 Est")
	fmt.Fprintf(w, ",HMM Most Likely Path")
	for _, state := range hmmStates {
		fmt.Fprintf(w, ",P(X=%.3f)", state)
	}
	fmt.Fprintln(w)

	for t, cp := range cps {
		igBinarySegmentIndex := segmentIndex(igBinarySegments, t)
		igBinarySegment := igBinarySegments[igBinarySegmentIndex]
		igBinaryEst := float64(igBinarySegment.Fails) / float64(igBinarySegment.Total)

		igMultiSegmentIndex := segmentIndex(igMultiSegments, t)
		igMultiSegment := igMultiSegments[igMultiSegmentIndex]
		igMultiEst := float64(igMultiSegment.Fails) / float64(igMultiSegment.Total)

		mlp := hmmStates[mostLikelyPath[t]]
		fmt.Fprintf(w, "%v,%v,%v,%v", cp.Position, cp.TotalCount-cp.HasUnexpectedCount, cp.HasUnexpectedCount, cp.TotalCount)
		fmt.Fprintf(w, ",%v,%.3f", igBinarySegmentIndex+1, igBinaryEst)
		fmt.Fprintf(w, ",%v,%.3f", igMultiSegmentIndex+1, igMultiEst)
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
	log.Printf("Evaluating on hardcoded scenarios...\n")
	predictors := ChangepointPredictors()
	if err := hardcoded.EvaluateHardcodedScenarios(ctx, predictors); err != nil {
		return err
	}
	log.Printf("Evaluating on streaming simulations...\n")
	if err := streaming.EvaluateSimulatedChangepoints(ctx, predictors); err != nil {
		return err
	}
	log.Printf("Evaluating on bulk simulations...\n")
	if err := bulk.EvaluateSimulatedChangepoints(ctx, predictors); err != nil {
		return err
	}
	log.Printf("Evaluating actual histories\n")
	if err := EvaluateActualHistories(ctx); err != nil {
		return err
	}
	return nil
}

func ChangepointPredictors() map[string]analysis.PredictorFactory {
	predictors := make(map[string]analysis.PredictorFactory)
	predictors["Advanced-HMM-0.500-0.0001"] = analysis.AdvancedHMMEstimator{
		HMM: analysis.AdvancedHMM{
			PrimaryTransitionProbability: 0.0001,
			RetryTransitionProbability:   0.0001,
			PrimaryLowerProb:             0.3,
			PrimaryUpperProb:             0.1,
			RetryLowerProb:               0.1,
			RetryUpperProb:               0.3,
		},
		EstimationOptions: analysis.EstimationOptions{
			Alpha: 0.500,
			Beta:  0.500,
		},
		UseChangepoints: true,
	}
	predictors["ID3-Verdict-16-0.5"] = analysis.InformationGainPredictor{
		ChangepointCost: float64(16),
		Measure:         analysis.MeasureVerdictRate,
		EstimationOptions: analysis.EstimationOptions{
			Alpha: 0.5,
			Beta:  0.5,
		},
	}
	predictors["Bayesian-1E-4-0.5"] = analysis.BayesianPredictor{
		ChangepointLikelihood: float64(0.0001),
		EstimationOptions: analysis.EstimationOptions{
			Alpha: 0.5,
			Beta:  0.5,
		},
	}
	return predictors
}

func EvaluateActualHistories(ctx context.Context) error {
	histories, err := testhistory.FetchTestHistories(ctx)
	if err != nil {
		return err
	}
	log.Printf("Got %v histories\n", len(histories))

	predictors := ActualHistoryPredictors()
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

		// log.Printf("%s,%s,%f", key.Estimator, key.Measurement, stat.Average())
		log.Printf("%35s %40s: %4f", key.Estimator, key.Measurement, stat.Average())
	}

	sortKey := evaluation.Key{
		Estimator:   "ID3-Binary-8-0.500", //"HMM-0.500",
		Measurement: "Internal/Overall/CrossEntropy",
	}
	comparatorKey := evaluation.Key{
		Estimator:   "ID3-Verdict-8-0.500",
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

func ActualHistoryPredictors() map[string]analysis.PredictorFactory {
	results := make(map[string]analysis.PredictorFactory)
	values := []int{5, 8, 10, 12, 15} //, 40, 99
	betas := []float64{0.5}
	for _, value := range values {
		for _, beta := range betas {
			results[fmt.Sprintf("ID3-Binary-%v-%.3f", value, beta)] = analysis.InformationGainPredictor{
				ChangepointCost: float64(value),
				Measure:         analysis.MeasureFailureRate,
				EstimationOptions: analysis.EstimationOptions{
					Alpha: beta,
					Beta:  beta,
				},
			}
		}
	}

	transitionProbabilities := []float64{0.1, 0.01, 0.001, 0.0001, 0.000001}
	for _, trPr := range transitionProbabilities {
		results[fmt.Sprintf("Bayesian-%.6f-0.5", trPr)] = analysis.BayesianPredictor{
			ChangepointLikelihood: trPr,
			EstimationOptions: analysis.EstimationOptions{
				Alpha: 0.5,
				Beta:  0.5,
			},
		}
	}

	transitionProbabilities = []float64{0.02, 0.01, 0.001, 0.0001, 0.000001}
	for _, trPr := range transitionProbabilities {
		results[fmt.Sprintf("HMM-0.500-%.6f", trPr)] = analysis.HMMEstimator{
			HMM: analysis.HMM{
				TransitionProbability: trPr,
				LowerProb:             0.3,
				UpperProb:             0.1,
			},
			EstimationOptions: analysis.EstimationOptions{
				Alpha: 0.500,
				Beta:  0.500,
			},
			UseChangepoints: true,
		}

		results[fmt.Sprintf("HMM2-0.500-%.6f", trPr)] = analysis.AdvancedHMMEstimator{
			HMM: analysis.AdvancedHMM{
				PrimaryTransitionProbability: trPr,
				RetryTransitionProbability:   trPr,
				PrimaryLowerProb:             0.3,
				PrimaryUpperProb:             0.1,
				RetryLowerProb:               0.1,
				RetryUpperProb:               0.3,
			},
			EstimationOptions: analysis.EstimationOptions{
				Alpha: 0.500,
				Beta:  0.500,
			},
			UseChangepoints: true,
		}
	}
	results["HMM-ViterbiPath"] = analysis.HMMEstimator{
		HMM: analysis.HMM{
			LowerProb:             0.3,
			UpperProb:             0.1,
			TransitionProbability: 0.01,
		},
	}
	results["HMM2-ViterbiPath"] = analysis.AdvancedHMMEstimator{
		HMM: analysis.AdvancedHMM{
			PrimaryTransitionProbability: 0.01,
			RetryTransitionProbability:   0.01,
			PrimaryLowerProb:             0.3,
			PrimaryUpperProb:             0.1,
			RetryLowerProb:               0.1,
			RetryUpperProb:               0.3,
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
