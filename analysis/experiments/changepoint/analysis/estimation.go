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

import "go.chromium.org/luci/analysis/experiments/changepoint/testhistory"

type Estimate struct {
	// Overall contains the estimate of the likelihood the
	// test fails just after this offset into the test history.
	Overall float64

	// PerReason[i] contains the estimate of the likelihood
	// the test fails for reason i just after this offset into the test
	// history.
	//
	// There is no need for the estimates for each reason to sum to
	// Overall, as the same verdict may fail for multiple
	// reasons. This simply estimates the presence or absence of the failure
	// reason in the following verdict.
	PerReason []float64

	// PrimaryReason[i] contains the estimate of the likelihood
	// the test fails primarily for reason i at this offset into the test
	// history.
	//
	// The sum of estimates for each offset must sum to Overall
	// and only the first failure reason of the verdict is being predicted.
	PrimaryReason []float64
}

// EstimationOptions specify the way in which estimates should be produced from a sample.
// This sample may be the test results between two changepoints, or from a sliding window.
type EstimationOptions struct {
	// Alpha parameter of Beta distribution that describes the prior of the failure rate
	// estimate (for overall failure reate and per-reason failure rate estimates).
	// Sum of alpha parameters for failure outcomes of the Dirichlet distribution that
	// describes the prior of the primary failure reason rate estimate (for primary failure
	// reason estimates).
	Alpha float64
	// Beta parameter of the Beta distribution that describes the prior of the failure rate
	// estimate  (for overall failure reate and per-reason failure rate estimates).
	// Alpha parameter for the "no failure" outcome of the Dirichlet distribution that
	// describes the prior of the primary failure-reason failure rate estimate
	// (for primary failure reason estimates). A higher value means a greater bias in
	// the prior towards lower failure rates.
	Beta float64
}

type Estimator struct {
	options                 EstimationOptions
	failures                int
	total                   int
	failuresByReason        []int
	failuresByPrimaryReason []int
}

func NewEstimator(opts EstimationOptions, numReasons int) *Estimator {
	if opts.Alpha <= 0.0 {
		panic("Alpha must be greater than zero")
	}
	if opts.Beta <= 0.0 {
		panic("Beta must be greater than zero")
	}
	return &Estimator{
		options:                 opts,
		failures:                0,
		total:                   0,
		failuresByReason:        make([]int, numReasons),
		failuresByPrimaryReason: make([]int, numReasons),
	}
}

func NewGroundTruthEstimator(numReasons int) *Estimator {
	return &Estimator{
		// Alpha = 0, Beta = 0 results in the raw
		// ratio of failing verdicts to total verdicts
		// being used for estimates, which is what
		// we want for ground truth data.
		options:                 EstimationOptions{Alpha: 0, Beta: 0},
		failures:                0,
		total:                   0,
		failuresByReason:        make([]int, numReasons),
		failuresByPrimaryReason: make([]int, numReasons),
	}
}

func (e *Estimator) Reset() {
	e.failures = 0
	e.total = 0
	for i := range e.failuresByReason {
		e.failuresByReason[i] = 0
	}
	for i := range e.failuresByPrimaryReason {
		e.failuresByPrimaryReason[i] = 0
	}
}

func (e *Estimator) AddSample(cp testhistory.CommitPosition) {
	e.incrementSample(cp, 1)
}

func (e *Estimator) AddSamples(cps []testhistory.CommitPosition) {
	for _, cp := range cps {
		e.incrementSample(cp, 1)
	}
}

func (e *Estimator) incrementSample(cp testhistory.CommitPosition, direction int) {
	e.failures += cp.HasUnexpectedCount * direction
	e.total += cp.TotalCount * direction
	for _, verdict := range cp.Verdicts {
		for i, present := range verdict.ReasonPresence {
			if present {
				e.failuresByReason[i] += direction
			}
		}
	}
	for _, verdict := range cp.Verdicts {
		reasonIndex := verdict.FailureReasonIndex
		if reasonIndex >= 0 {
			// Only if the verdict failed.
			e.failuresByPrimaryReason[verdict.FailureReasonIndex] += direction
		}
	}
}

func (e *Estimator) RemoveSample(cp testhistory.CommitPosition) {
	e.incrementSample(cp, -1)
}

func (e *Estimator) Estimate() Estimate {
	return Estimate{
		Overall:       EstimateOne(e.failures, e.total, e.options.Alpha, e.options.Beta),
		PerReason:     EstimateMany(e.failuresByReason, e.total, e.options.Alpha, e.options.Beta),
		PrimaryReason: EstimateCategorical(e.failuresByPrimaryReason, e.total, e.options.Alpha, e.options.Beta),
	}
}

// EstimateOne estimates the failing rate of the test, given the emperical
// data (failures + total). As cross-entropy results in an infinite
// penalty being generated if the predicted probability is 0.0 and
// the event actually occurs, (or 1.0 and the event does not),
// the estimate produced here is biased towards some prior.
//
// Specifically, we use the following Bayes estimator for the
// mean of a binomial distribution, which uses a Beta distribution
// as the prior distribution. The estimate is:
// (x + alpha) / (n + alpha + beta).
// (See https://en.wikipedia.org/wiki/Binomial_distribution,
// "Estimation of parameters".)
//
// Alpha and beta are the parameters of the beta distribution
// which is assumes to represent the prior of the failure rate
// of a test: https://en.wikipedia.org/wiki/Beta_distribution.
// alpha = beta = 0.25 or similar are expected to be reasonable
// values given most tests are either consistently passing or
// consistently failing.
func EstimateOne(failures, total int, alpha, beta float64) float64 {
	return (float64(failures) + alpha) / (float64(total) + (alpha + beta))
}

// EstimateMany is the same as Estimate, but for predicting the rate of
// occurance of individual failure reasons. The probability of individual
// reasons is predicted independently; a verdict is allowed to fail for
// multiple reasons and so there is no requirement for the probabilities
// to add up to a value no more than 1.0.
//
// This is in contrast to EstimateCategorical below, which assumes a
// verdict can fail for only one reason, and so the probabilities of
// failing for a given reason are additive.
func EstimateMany(failuresByReason []int, total int, alpha, beta float64) []float64 {
	results := make([]float64, len(failuresByReason))
	for i := range results {
		results[i] = EstimateOne(failuresByReason[i], total, alpha, beta)
	}
	return results
}

// EstimateCategorical is similar to Estimate, but for predicting the rate
// of occurance of individual failure reasons, where the failure reason
// is treated as categorical data (i.e. a verdict can fail for only one of
// N different reasons). To be precise, this treats samples as coming from
// a multinomial distribution rather than the binomial distribution.
//
// Instead of the Beta distribution prior assumed in Estimate, a Dirichlet
// distribution is assumed as the prior. Rather than expose all the parameters,
// we expose a single density parameter for (the sum of density of) all
// failure reasons (alpha) and a second density parameter for the
// "test did not fail" outcome (beta).
func EstimateCategorical(failuresByReason []int, total int, alpha, beta float64) []float64 {
	results := make([]float64, len(failuresByReason))
	for i, failures := range failuresByReason {
		numerator := float64(failures) + (alpha / float64(len(failuresByReason)))
		denominator := float64(total) + (alpha + beta)
		results[i] = numerator / denominator
	}
	return results
}
