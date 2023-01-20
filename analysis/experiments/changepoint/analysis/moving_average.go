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

package analysis

import (
	"go.chromium.org/luci/analysis/experiments/changepoint/testhistory"
)

type MovingAveragePredictor struct {
	WindowSize        int
	EstimationOptions EstimationOptions
}

func (mva MovingAveragePredictor) Instantiate() Predictor {
	return mva
}

func (mva MovingAveragePredictor) Predict(history []testhistory.CommitPosition, numReasons int) Prediction {
	if len(history) <= mva.WindowSize/2 {
		panic("History length must be more than half the window size")
	}

	// E.g. windowSize = 10
	// startIndex = -5
	// endIndex   = 5
	// Leads to inclusion of samples 0, 1, 2, 3, 4, 5 for prediction of failure rate between
	// samples 0 and 1.
	startIndex := -(mva.WindowSize / 2) // Exclusive lower bound of commits included in sliding window.
	endIndex := mva.WindowSize / 2      // Inclusive upper bound of commits included in sliding window.

	estimator := NewEstimator(mva.EstimationOptions, numReasons)

	for i := 0; i <= endIndex; i++ {
		estimator.AddSample(history[i])
	}

	var result Prediction
	result.ByTimestep = make([]Estimate, len(history))

	for t := range history {
		result.ByTimestep[t] = estimator.Estimate()

		startIndex++
		endIndex++
		// Exclude the newly excluded sample.
		if startIndex >= 0 {
			estimator.RemoveSample(history[startIndex])
		}
		// Include the newly included sample.
		if endIndex < len(history) {
			estimator.AddSample(history[endIndex])
		}
	}
	return result
}
