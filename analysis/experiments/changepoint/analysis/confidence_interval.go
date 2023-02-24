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

package analysis

import (
	"math"

	"gonum.org/v1/gonum/mathext"

	"go.chromium.org/luci/analysis/experiments/changepoint/testhistory"
)

// ChangepointPositionConfidenceInterval returns the (100% - (2 * tail)) two-tailed
// confidence interval for a changepoint that occurs in the given slice of history.
// E.g. tail = 0.005 gives the 99% confidence interval.
//
// The convention is used that changepoints are specified as occuring immediately
// prior to a given index.
//
// A Bayes estimator for the changepoint is used along the lines of Chapter 2 /
// "Bayesian Formulation" in "Hierarchical Bayesian Analysis of Changepoint Problems"
// https://www.webpages.uidaho.edu/~stevel/565/literature/bayes_changepoint_poisson_1.pdf
// However, we do not allow consideration of the case where no changepoint exists;
// this assumes the changepoint exists in the history and simply describes its likely
// position.
func ChangepointPositionConfidenceInterval(history []testhistory.CommitPosition, tail float64) (min int, max int) {
	totalUnexpected := 0
	totalRuns := 0
	totalUnexpectedAfterRetry := 0
	totalRetried := 0
	for _, cp := range history {
		totalUnexpected += cp.HasUnexpectedCount
		totalRuns += cp.TotalCount

		for _, v := range cp.Verdicts {
			if v.ResultCount > 1 {
				totalRetried += 1
				if v.ResultCount == v.UnexpectedResultCount {
					totalUnexpectedAfterRetry += 1
				}
			}
		}
	}

	// leftUnexpected stores the total number of verdicts with any unexpected results in commitPositions[0...i-1 (inclusive)]
	leftUnexpected := 0

	// leftRuns stores the total number of verdicts in commitPositions[0...i-1 (inclusive)]
	leftRuns := 0

	leftRetried := 0
	leftUnexpectedAfterRetry := 0

	// changepointLogLikelihoods[t] store the Log-likelihood of the observing the given test sequence,
	// with a changepoint just after position t in the history (i.e. between t and t+1).
	changepointLogLikelihoods := make([]float64, len(history)-1)

	// Parameters of a Beta distribution describing the assumed prior
	// of the test failure rate (before and after the transition).
	// Alpha = 0.3, Beta = 0.5 lead to the assumption that tests tend
	// tends to be biased towards consistently passing or consistently
	// failing.
	// Also, that consistently passing is more likely than consistently
	// failing.
	const firstTryAlpha = 0.3
	const firstTryBeta = 0.5
	firstTrySL := NewSequenceLikelihood(firstTryAlpha, firstTryBeta)

	const retryAlpha = 0.5
	const retryBeta = 0.5
	retrySL := NewSequenceLikelihood(retryAlpha, retryBeta)

	for t := 0; t < len(history)-1; t++ {
		leftRuns += history[t].TotalCount
		leftUnexpected += history[t].HasUnexpectedCount

		for _, v := range history[t].Verdicts {
			if v.ResultCount > 1 {
				leftRetried += 1
				if v.ResultCount == v.UnexpectedResultCount {
					leftUnexpectedAfterRetry += 1
				}
			}
		}

		rightRuns := totalRuns - leftRuns
		rightUnexpected := totalUnexpected - leftUnexpected

		rightRetried := totalRetried - leftRetried
		rightUnexpectedAfterRetry := totalUnexpectedAfterRetry - leftUnexpectedAfterRetry

		leftLogLikelihood := firstTrySL.LogLikelihood(leftUnexpected, leftRuns) + retrySL.LogLikelihood(leftUnexpectedAfterRetry, leftRetried)
		rightLogLikelihood := firstTrySL.LogLikelihood(rightUnexpected, rightRuns) + retrySL.LogLikelihood(rightUnexpectedAfterRetry, rightRetried)
		changepointLogLikelihoods[t] = leftLogLikelihood + rightLogLikelihood
	}

	// Log-likelihood of observing the given test sequence.
	observationLogLikelihood := AddLogLikelihoods(changepointLogLikelihoods)

	// Stores the likelihood of P(C <= t | Y_0, Y_1 ... Y_{L-1}).
	// C is the position of the changepoint. Y are the observations (test results).
	// N.B. a changepoint at position t means that the changepoint occurs in between t and t+1.
	cumulativeLikelihood := 0.0

	min = 1
	max = len(history) - 1

	for t := 0; t < len(history)-1; t++ {
		// Calculate the likelihood of the changepoint being at position t given the
		// observed test history, by Bayes' theorem:
		// P(C = t | Y_0, Y_1 ... Y_{L-1}) = P(Y_0, Y_1 .... Y{L_1}, C = t) / P(Y_0, Y_1 ... Y_{L-1}).
		changepointLikelihood := math.Exp(changepointLogLikelihoods[t] - observationLogLikelihood)

		cumulativeLikelihood += changepointLikelihood
		if cumulativeLikelihood < tail {
			// Convert to the convention used elsewhere, that the changepoint occurs immediatly
			// prior to the given index.
			min = t + 1
		}
		if cumulativeLikelihood > (1.0-tail) && max == (len(history)-1) {
			max = t + 1
		}
	}
	return
}

// observationLogLikelihood returns the log likelihood of observing the given
// history given that the history consists of two segments with different
// failure rates.
func observationLogLikelihood(history []testhistory.CommitPosition, leftMaxFailureRate float64, rightMaxFailureRate float64) float64 {
	totalUnexpected, totalRuns := CountTotals(history)

	// Parameters of a Beta distribution describing the assumed prior
	// of the test failure rate (before and after the transition).
	// Alpha = 0.3, Beta = 0.5 lead to the assumption that tests tend
	// tends to be biased towards consistently passing or consistently
	// failing.
	// Also, that consistently passing is more likely than consistently
	// failing.
	const alpha = 0.3
	const beta = 0.5
	sl := NewSequenceLikelihood(alpha, beta)

	// leftUnexpected stores the total number of verdicts with any unexpected results in commitPositions[0...i-1 (inclusive)]
	leftUnexpected := 0

	// leftRuns stores the total number of verdicts in commitPositions[0...i-1 (inclusive)]
	leftRuns := 0

	// The prior probability of the changepoint occuring in any given
	// position. Assume a uniform prior.
	changepointLogPrior := -math.Log(float64(len(history) - 1))

	observationLogLikelihood := -math.MaxFloat32
	for t := 0; t < len(history)-1; t++ {
		leftRuns += history[t].TotalCount
		leftUnexpected += history[t].HasUnexpectedCount

		rightRuns := totalRuns - leftRuns
		rightUnexpected := totalUnexpected - leftUnexpected

		leftLogLikelihood := sl.LogLikelihoodPartial(leftUnexpected, leftRuns, leftMaxFailureRate)
		rightLogLikelihood := sl.LogLikelihoodPartial(rightUnexpected, rightRuns, rightMaxFailureRate)
		changepointLikelihood := changepointLogPrior + leftLogLikelihood + rightLogLikelihood
		observationLogLikelihood = AddLogLikelihood(observationLogLikelihood, changepointLikelihood)
	}
	return observationLogLikelihood
}

type FailureRateInterval struct {
	MinRate float64
	MaxRate float64
}

func SegmentFailureRateConfidenceIntervalSlow(history []testhistory.CommitPosition) FailureRateInterval {
	const alpha = 0.3
	const beta = 0.5
	sl := NewSequenceLikelihood(alpha, beta)

	totalUnexpected, totalRuns := CountTotals(history)
	totalLogLikelihood := sl.LogLikelihood(totalUnexpected, totalRuns)

	// Find x such that P(Y AND p <= x) / P(Y) = 0.005
	targetLowerProb := math.Log(0.005)
	minRate := BinarySearch(func(x float64) float64 {
		return sl.LogLikelihoodPartial(totalUnexpected, totalRuns, x) - totalLogLikelihood
	}, targetLowerProb, 0.0001)

	// Find x such that P(Y AND p <= x) / P(Y) = 0.995
	targetUpperProb := math.Log(0.995)
	maxRate := BinarySearch(func(x float64) float64 {
		return sl.LogLikelihoodPartial(totalUnexpected, totalRuns, x) - totalLogLikelihood
	}, targetUpperProb, 0.0001)

	return FailureRateInterval{MinRate: minRate, MaxRate: maxRate}
}

func SegmentFailureRateConfidenceInterval(totalUnexpected, totalRuns int) FailureRateInterval {
	const alpha = 0.3
	const beta = 0.5
	sl := NewSequenceLikelihood(alpha, beta)

	// Due to the shape of the beta distribution prior for p,
	// and the fact it is a continuous distribution, the lower
	// tail of the a confidence interval will never include
	// the probability 0.0, when it is in fact a fairly common value.
	// Unless the segment has failures, we should allow this
	// probability to be part of the confidence interval.
	minRate := 0.0
	if totalUnexpected > 0 {
		minRate = sl.ProbabilityCI(totalUnexpected, totalRuns, 0.005)
	}

	// Same for the upper tail. Unless there are passes in the
	// segment, allow the upper tail of the confidence interval
	// to include the probability 1.0.
	maxRate := 1.0
	if totalUnexpected < totalRuns {
		maxRate = sl.ProbabilityCI(totalUnexpected, totalRuns, 0.995)
	}
	return FailureRateInterval{MinRate: minRate, MaxRate: maxRate}
}

func ChangepointFailureRateConfidenceInterval(history []testhistory.CommitPosition) (left, right FailureRateInterval) {
	totalProb := observationLogLikelihood(history, 1.0, 1.0)
	totalProb2 := observationLogLikelihood(history, 0.1, 0.1)
	if totalProb2 >= totalProb {
		panic("hello")
	}

	targetLowerProb := math.Log(0.005)
	targetUpperProb := math.Log(0.995)

	leftMinRate := BinarySearch(func(x float64) float64 {
		return observationLogLikelihood(history, x, 1.0) - totalProb
	}, targetLowerProb, 0.0001)
	leftMaxRate := BinarySearch(func(x float64) float64 {
		return observationLogLikelihood(history, x, 1.0) - totalProb
	}, targetUpperProb, 0.0001)
	left = FailureRateInterval{MinRate: leftMinRate, MaxRate: leftMaxRate}

	rightMinRate := BinarySearch(func(x float64) float64 {
		return observationLogLikelihood(history, 1.0, x) - totalProb
	}, targetLowerProb, 0.0001)
	rightMaxRate := BinarySearch(func(x float64) float64 {
		return observationLogLikelihood(history, 1.0, x) - totalProb
	}, targetUpperProb, 0.0001)
	right = FailureRateInterval{MinRate: rightMinRate, MaxRate: rightMaxRate}

	return left, right
}

// BinarySearch attempts to find x such that f(x) = y + error,
// where error < episilon, 0 <= x <= 1.0, and
// f is monotonically increasing with respect to x.
func BinarySearch(f func(x float64) float64, y, epsilon float64) float64 {
	x := 0.5
	increment := 0.25
	for i := 0; i < 64; i++ {
		yObserved := f(x)
		if math.Abs(yObserved-y) < epsilon {
			return x
		}
		if yObserved < y {
			x += increment
		} else {
			x -= increment
		}
		increment /= 2.0
	}
	panic("did not converge")
}

func CountTotals(history []testhistory.CommitPosition) (unexpected, total int) {
	totalUnexpected := 0
	totalRuns := 0
	for _, cp := range history {
		totalUnexpected += cp.HasUnexpectedCount
		totalRuns += cp.TotalCount
	}
	return totalUnexpected, totalRuns
}

// SequenceLikelihood is used to compute the likelihood of observing
// a particular sequence of test results, assuming the failure rate p of
// the test remains constant over the sequence, and p is unknown but
// distributed by Beta(a,b) for some a and b where a > 0 and b > 0.
// See: https://en.wikipedia.org/wiki/Beta_distribution.
//
// Values like a = 0.5, b = 0.5 are quite reasonable
// choices (test results tend towards either passing conssitently
// or failing consistently).
//
// a = 1, b = 1 indicates an uninformative (uniform) prior.
type SequenceLikelihood struct {
	a float64
	b float64
	// Stores ln(Beta(a, b)), where Beta is Euler's beta function,
	// equal to (Gamma(a+b) / (Gamma(a) * Gamma(b)).
	logK float64
}

func NewSequenceLikelihood(alpha, beta float64) SequenceLikelihood {
	return SequenceLikelihood{
		a:    alpha,
		b:    beta,
		logK: Lgamma(alpha+beta) - (Lgamma(alpha) + Lgamma(beta)),
	}
}

func Lgamma(x float64) float64 {
	value, _ := math.Lgamma(x)
	return value
}

func (s SequenceLikelihood) LogLikelihood(x, n int) float64 {
	return s.LogLikelihoodPartial(x, n, 1.0)
}

// LogLikelihoodPartial returns the log-likelihood of:
//   - observing a particular binary sequence Y_0, Y_1 ... Y_{n-1}, AND
//   - concurrently, the underlying proportion p (= P(Y_i = 1)) that led
//     to that sequence being less than or equal to maxProportion.
//
// i.e. the method returns log(P(Y AND p <= maxProportion)).
//
// The following assumptions are made:
//   - Y ~ BernoilliProcess(p, n), i.e. Y is n independent samples of a
//     bernoilli process with probability p of observing a 1.
//   - p ~ Beta(a, b), i.e. p is unknown but taken from a Beta distribution
//     with parameters a and b. If a = b = 1 is provided, the Beta distribution
//     collapses to the uniform (uninformative) prior.
//     In practice, where test failure rate is being modelled, a and b < 1
//     make more sense as tests tend towards being either consistently
//     failing or consistently passing.
//
// maxProportion must be between 0.0 and 1.0 (inclusive), and if it is 1.0,
// the method returns P(Y).
//
// While the method returns the probability of observing a precise sequence Y,
// the only statistics needed to evaluate this probability is x (the number
// of elements that are true) and n (the total), so these are the only values
// accepted as arguments. (As such, inputs are also constrained as 0 <= x <= n.)
//
// Log-likelihoods are returned, as for larger values of n (e.g. n > 100)
// the probabilities for any particular sequence can get very small.
// Working in log-probabilities avoids floating point precision issues.
//
// [1] https://en.wikipedia.org/wiki/Beta_distribution.
func (s SequenceLikelihood) LogLikelihoodPartial(x, n int, maxProportion float64) float64 {
	// The likelihood of observing a particular binary sequence Y
	// (consisting of elements Y_0, Y_1 ... Y_{n-1}), sampled from
	// a Bernoilli process with probability p is given by:
	//   P(Y | p) = p^x * (1-p)^(n-x)
	//
	// Where x is the total number of 'true' values in the sequence
	// and n is the total number of values in the sequence.
	//
	// However, we do not know p, only its prior, p ~ Beta(a, b).
	//
	// Thus the likelihood of observing a particular sequence
	// (not knowing p) is given by integrating over the possible
	// values of p as follows:
	//  P(Y) = {Integral over p, from 0 to 1} beta_pdf(p) * p^x * (1-p)^(n-x) dp
	//
	// Where beta_pdf(p) is the probability density function of the
	// Beta distribution, i.e.
	//   beta_pdf(p) = K * p^(a-1) * (1-p)^(b-1), where K = 1 / Beta(a, b).
	// And Beta is Euler's beta function.
	//
	// More generally, the joint probability of Y and some value of p
	// is as follows:
	// P(Y AND p <= maxProportion)
	//    = {Integral over p, from 0 to maxProportion} beta_pdf(p) * p^x * (1-p)^(n-x) dp
	//
	// Simplifying we have:
	//    = {Integral over p from 0 to maxProportion} (K * p^(a-1) * (1-p)^(b-1)) * p^x * (1-p)^(n-x) dp
	//          // Expanding beta_pdf()
	//    = K * {Integral over p from 0 to maxProportion} (p^(a-1) * (1-p)^(b-1)) * p^x * (1-p)^(n-x) dp
	//          // Moving the constant K out of the integral.
	//    = K * {Integral over p from 0 to maxProportion} p^(x+a-1) * (1-p)^(n-x+b-1) dp
	//          // using the rule that b^i * b^j = b^(i+j)
	//    = K * B(maxProportion; (x+a-1)+1, (n-x+b-1)+1)
	//          // Rewriting integral in terms of Euler's Incomplete Beta function, B.
	//    = K * B(maxProportion; x+a, n-x+b)
	//          // Simplifying arguments.
	// For a > 0, b > 0, x <= n, n >= 0, x >= 0.

	// Fortunately for us, Euler's Incomplete Beta function B is well-studied and
	// there are efficient algorithms for calculating it.
	//
	// The incomplete beta function B(k; c, d) can be rewritten in terms of the
	// Beta function, Beta, and the regularized incomplete beta function I_k:
	//   B(k; c, d) = Beta(c, d) * I_k(c, d).
	//
	// The function for I_k is available in gonum's mathext library as RegIncBeta.
	//
	// The Beta function itself can be rewritten in terms of the Gamma function:
	//   Beta(c, d) = Gamma(c) * Gamma(d) / Gamma(c + d)
	//
	// Where the Gamma function is built into go's standard math library.
	//
	// As we are going to worth with logarithms, we use the properties that
	// log(A*B) = log(A) + log(B), and that log(A/B) = log(A) - log(B).

	c := float64(x) + s.a
	d := float64(n-x) + s.b

	// Implement Euler's Beta using the Gamma function, using:
	// Beta(c, d) = Gamma(c) * Gamma(d) / Gamma(c + d).
	//
	// Note we are dealing with logarithms, so we use that:
	// log(A*B) = log(A) + log(B), and that log(A/B) = log(A) - log(B).
	logGammaC, _ := math.Lgamma(c)
	logGammaD, _ := math.Lgamma(d)
	logGammaCD, _ := math.Lgamma(c + d)
	logBeta := logGammaC + logGammaD - logGammaCD

	logRegIncBeta := 0.0
	if maxProportion < 1.0 {
		logRegIncBeta = math.Log(mathext.RegIncBeta(c, d, maxProportion))
	}

	// K * Beta(c, d) * I_{maxProportion}(c, d)
	return s.logK + logBeta + logRegIncBeta
}

// ProbabilityCI returns the probability q such that:
// P(Y AND p <= q) / P(Y) = frac
//
// For example, if frac = 0.005 is used, this returns the minimum
// probability that could have produced the sequence Y in a 1%
// two-sided confidence interval. Similarly, if frac = 0.995 is
// used, this returns the maximum probability that could have
// produced the sequence Y in a 1% two-sided confidence interval.
//
// The following assumptions are made:
//   - Y ~ BernoilliProcess(p, n), i.e. Y is n independent samples
//     of a bernoilli process with probability p of observing a 1.
//   - p ~ Beta(a, b), i.e. p is unknown but taken from a Beta distribution
//     with parameters a and b. If a = b = 1 is provided, the Beta distribution
//     collapses to the uniform (uninformative) prior.
//     In practice, where test failure rate is being modelled, a and b < 1
//     make more sense as tests tend towards being either consistently
//     failing or consistently passing.
func (s SequenceLikelihood) ProbabilityCI(x, n int, frac float64) float64 {
	// We want to find probability q such that:
	// P(Y AND p <= q) / P(Y) = frac       {Equation 1}
	//
	// We have that:
	//   P(Y AND p <= maxProportion) = K * B(maxProportion; x+a, n-x+b)   {Equation 2}
	// where:
	//   K = 1 / Beta(a, b),
	//   B is is the incomplete Beta function,
	//   Beta is Euler's Beta function
	//   a and b are the parameters to the Beta distribution used as prior for p.
	//
	// (For derivation of this expansion, see comment thread in
	//  LogLikelihoodPartial.)
	//
	// Substituting Equation 2 into Equation 1, we are solving for:
	//    K * B(q; x+a, n-x+b) / K * B(1.0; x+a, n-x+b) = frac
	//
	// Substituting B(q; c, d) = Beta(c, d) * I_q(c, d), where I_q
	// is the regularised incomplete beta function, we have:
	//    K * Beta(x+a, n-x+b) * I_q(x+a, n-x+b) / K * Beta(x+a, n-x+b) * I_1(x+a, n-x+b) = frac
	//
	// Simplifying:
	//    I_q(x+a, n-x+b) / I_1(x+a, n-x+b) = frac
	//         // Cancelling common terms
	//    I_q(x+a, n-x+b) = frac
	//         // Using that I_1(c, d) = 1 for all c, d.
	//
	// This shows that we simply need the inverse regularised
	// incomplete beta function.
	c := float64(x) + s.a
	d := float64(n-x) + s.b
	return mathext.InvRegIncBeta(c, d, frac)
}

const failureRateCount = 101

var logFailureRatePriors [failureRateCount]float64
var logFailureRates [failureRateCount]float64

func init() {
	// Do not model failure rates 0% and 100% as this creates problems
	// when working with log-likelihoods.
	logFailureRates[0] = math.Log(0.001)
	logFailureRatePriors[0] = math.Log(0.3)
	for i := 1; i <= 99; i++ {
		logFailureRates[i] = math.Log(float64(i-1)*0.01 + 0.005)
		logFailureRatePriors[i] = math.Log((1.0 - 0.3 - 0.1) / 99.0)
	}
	logFailureRates[100] = math.Log(0.999)
	logFailureRatePriors[100] = math.Log(0.1)
}

// Likelihood returns the log-likelihood of observing the given set of passes and failures.
func Likelihood(failures, total int) float64 {
	// Probability of observing a specific sequence Y_0 ... Y_L-1
	// with L observations, where the test has a constant failure
	// rate over the period.
	// Obtained by summing over a range of possible failure rates
	// the test could have had.
	var logLikelihoods [failureRateCount]float64
	for j := 0; j < failureRateCount; j++ {
		// Probability of observing a specific sequence Y_0 ... Y_L-1
		// with L observations, and the true failure rate of the test
		// being p.
		//
		// prior of test having failure rate p (where p = logLikelihoods[j]) *
		//  p^failures * (1-p)^(total-failures).
		logLikelihoods[j] = logFailureRatePriors[j] +
			logFailureRates[j]*float64(failures) +
			logFailureRates[(failureRateCount-1)-j]*float64(total-failures)
	}
	return AddLogLikelihoods(logLikelihoods[:])
}

func AddLogLikelihoods(x []float64) float64 {
	if len(x) == 1 {
		return x[0]
	}
	maxValue := -math.MaxFloat64
	for i := 0; i < len(x); i++ {
		if x[i] > maxValue {
			maxValue = x[i]
		}
	}

	// Rearrange:
	//
	//   log(e^x + e^y + e^z + ...)
	// = log(e^a * (e^(x-a) + e^(y-a) + e^(z-a))),
	//   letting a = max(x, y, z, ...)
	// = log(e^a) + log(e^(x-a) + e^(y-a) + e^(z-a))
	// = a + log(e^(x-a) + e^(y-a) + e^(z-a))
	//
	// This keeps us running into limits of float64s
	// (e.g. max exponent of 10^(+/-308)) when
	// adding very small (or very large) values.
	sum := 0.0
	for i := 0; i < len(x); i++ {
		sum += math.Exp(x[i] - maxValue)
	}
	return maxValue + math.Log(sum)
}

func AddLogLikelihood(x, y float64) float64 {
	// Rearrange:
	//   log(e^x + e^y + e^z + ...)
	// = log(e^a * (e^(x-a) + e^(y-a) + e^(z-a))),
	// Swap x and y such that x >= y.
	if x < y {
		x, y = y, x
	}
	return x + math.Log(1+math.Exp(y-x))
}
