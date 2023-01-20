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

type PredictorFactory interface {
	// Instantiate instantiates a predictor. The predictor can only be used
	// on a single thread.
	Instantiate() Predictor
}

type Predictor interface {
	// Predict predicts the test verdict pass rate just after each commit position
	// in the given test history.
	Predict(history []testhistory.CommitPosition, numReasons int) Prediction
}

type PredictionType int

const (
	// Only the failure rate of the test is predicted.
	// This is the mean of the binomial distribution (
	// or Bernoulli processs) from which the test results
	// are sampled.
	PredictionTypeSingle PredictionType = iota

	// The failure rate of the test is predicted, broken
	// down by failure reason. The failure reason is considered
	// categorical data (a verdict can fail only for one reason),
	// i.e. we are predicting the mean of a multinomial distribution.
	//
	// The sum of the individual failure reasons should
	// add up to the overall failure rate of the test.
	PredictionTypeCategorical PredictionType = iota

	// The failure reason of the test is predicted, as well
	// as the rate of occurance of particular failure reasons.
	// This model accepts that verdicts can fail for multiple
	// reasons similtaenously, and the sum of rates of the individual
	// reasons may not add up to the overall failure rate of the test.
	//
	// This is effectively predicting the means of multiple
	// binomial distributions (or Bernoulli processes), representing
	// the production of individual failure reasons.
	PredictionTypeMany PredictionType = iota
)

type Prediction struct {
	// ByTimestep[t] contains the prediction of the failure rate of the
	// test at offset t+0.5 into the history.
	ByTimestep []Estimate

	// Whether the algorithm uses a changepoint-based approach to predictions
	// (same prediction for range of commits, seperated by changepoints).
	IsChangepointBased bool

	// The changepoints identified by the algorithm (if any). These are indexes
	// into the provided test history. The changepoint is assumed to occur
	// immediately prior to the given history index.
	Changepoints []int
}
