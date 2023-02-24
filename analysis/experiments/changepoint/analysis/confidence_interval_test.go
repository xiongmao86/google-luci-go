// Copyright 2022 The LUCI Authors.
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

package analysis

import "testing"

func BenchmarkLikelihood(b *testing.B) {
	for i := 0; i < b.N; i++ {
		Likelihood(10000, 20000)
	}
}

func BenchmarkLikelihood2(b *testing.B) {
	sl := NewSequenceLikelihood(0.3, 0.5)
	for i := 0; i < b.N; i++ {
		sl.LogLikelihood(10000, 20000)
	}
}

func BenchmarkLikelihood3(b *testing.B) {
	sl := NewSequenceLikelihood(0.3, 0.5)
	for i := 0; i < b.N; i++ {
		sl.LogLikelihoodPartial(10000, 20000, 0.5)
	}
}

func BenchmarkLikelihood4(b *testing.B) {
	sl := NewSequenceLikelihood(0.3, 0.5)
	for i := 0; i < b.N; i++ {
		sl.LogLikelihoodPartial(10000, 20000, 1.0)
	}
}

func BenchmarkPositionConfidenceInterval(b *testing.B) {
	b.StopTimer()
	testData := testData()
	b.StartTimer()
	for i := 0; i < b.N; i++ {
		ChangepointPositionConfidenceInterval(testData, 0.005)
	}
}

func BenchmarkConfidenceInterval(b *testing.B) {
	b.StopTimer()
	testData := testData()
	left, right := ChangepointFailureRateConfidenceInterval(testData)
	if left.MaxRate > right.MaxRate {
		panic("hello")
	}

	b.StartTimer()
	for i := 0; i < b.N; i++ {
		ChangepointFailureRateConfidenceInterval(testData)
	}
}

func BenchmarkSegmentFailureRateConfidenceIntervalSlow(b *testing.B) {
	b.StopTimer()
	testData := testData()
	// leftA := SegmentFailureRateConfidenceInterval(testData[:77])
	// rightA := SegmentFailureRateConfidenceInterval(testData[77:])
	// leftB := SegmentFailureRateConfidenceIntervalSlow(testData[:77])
	// rightB := SegmentFailureRateConfidenceIntervalSlow(testData[77:])

	b.StartTimer()
	for i := 0; i < b.N; i++ {
		SegmentFailureRateConfidenceIntervalSlow(testData)
	}
}

func BenchmarkSegmentFailureRateConfidenceInterval(b *testing.B) {
	b.StopTimer()
	testData := testData()
	failures, total := CountTotals(testData)

	b.StartTimer()
	for i := 0; i < b.N; i++ {
		SegmentFailureRateConfidenceInterval(failures, total)
	}
}

// func BenchmarkConfidenceInterval(b *testing.B) {
// 	a := BayesianPredictor{
// 		ChangepointLikelihood: 0.001,
// 		EstimationOptions: EstimationOptions{
// 			Alpha: 0.5,
// 			Beta:  0.5,
// 		},
// 	}
// }
