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

import (
	"fmt"
	"math"

	"go.chromium.org/luci/analysis/experiments/changepoint/testhistory"
)

const stateCount = 29

var states = HMMStates()

// The states that are modelled by the hidden markov model.
// Each state represents a level of flakiness a test could have.
func HMMStates() []float64 {
	// TODO: Use some sort of exponential distribution.
	var results []float64
	// 0.00 to 0.10 in 0.01 increments.
	for i := 0; i <= 10; i++ {
		results = append(results, float64(i)*0.01)
	}
	// 0.15 to 1.00 in 0.05 increments.
	for i := 3; i <= 20; i++ {
		results = append(results, float64(i)*0.05)
	}
	if len(results) != stateCount {
		panic(fmt.Sprintf("unexpected state count, got %v, want %v", len(results), stateCount))
	}
	// 29 states
	return results
}

// Probabilities of a test having different levels of test failure rate.
// Estimated from a sample of "interesting" test variants; the true
// distribution likely has far more consistently passing tests.
var likelihoodTable = []float64{
	0.31132919138907517, // Probability of 0% flaky test
	0.06502540765868917, // Probability of 1% flaky test.
	0.04196321362801587,
	0.03137590894114002,
	0.02135620277709519,
	0.024055435380976962,
	0.022134099804384827,
	0.014478471762842492,
	0.01155217732396807,
	0.009777955390590927,
	0.009344239253429656,
	0.02998404792496038,
	0.008418780065720105,
	0.007804031171721484,
	0.007429631434911379,
	0.007003147637679504,
	0.005903719839110151,
	0.004921579289628359,
	0.00535529542678963,
	0.0048774003449433695,
	0.0051299155313154435,
	0.0044673434903418265,
	0.004239889202794868,
	0.00428737596186617,
	0.003355076886781531,
	0.0037001548113197447,
	0.0034496579523698276,
	0.002620517834417652,
	0.0026204617697670363,
	0.0026445135048810725,
	0.0028877219592509783,
	0.014246532303246295,
	0.002647540996014308,
	0.004754450566143645,
	0.00278400235561236,
	0.012899859395462721,
	0.0184876549283547,
	0.002540345384037531,
	0.012597614863994726,
	0.03637642725883496,
	0.010772037710653814,
	0.0025712930711772695,
	0.0021203090216264345,
	0.013082910479722229,
	0.004545609742601022,
	0.0024956618574970015,
	0.0015611762610383587,
	0.0010927561051461126,
	0.002334307793025681,
	0.0013923655980351806,
	0.0017976569573344085,
	0.0016821637770665415,
	0.0015092043299178189,
	0.0015232765572223016,
	0.0014517380630369627,
	0.001091971200037496,
	0.0008225244891795504,
	0.0012060627640399762,
	0.0009954839363282733,
	0.0010123033315129141,
	0.0008393438843641912,
	0.0010137049477783008,
	0.0007512102535966735,
	0.0006377354007509636,
	0.0009736747872388558,
	0.0005547036531894535,
	0.0005276804915927973,
	0.0005285775260026448,
	0.0007675811315763906,
	0.0007717299157219352,
	0.0009102096027421445,
	0.000770384364107164,
	0.0007956695215347407,
	0.0008832425057961038,
	0.0006990140638736715,
	0.0010504833585820487,
	0.0007555832963446801,
	0.0005340157971123453,
	0.0007156092004558505,
	0.0005954626541868997,
	0.0006160383809627769,
	0.0006746820055065579,
	0.00045154469605698994,
	0.0006972199950539765,
	0.0006830356384482628,
	0.000976926536974553,
	0.0005215694446757111,
	0.0007551347791397564,
	0.0007426884267031222,
	0.001064835909139609,
	0.0006646464330463889,
	0.0009730020114314702,
	0.0016328268845249285,
	0.001621389695799373,
	0.0019249237142315238,
	0.0025912520867963766,
	0.0028368152564921326,
	0.00371456342652792,
	0.005414555762490181,
	0.030466091790952186,
	0.0800128343198189,
}

func realStateLikelihoods() []float64 {
	states := HMMStates()
	likelihoods := make([]float64, stateCount)
	lastIndex := -1
	for i := 0; i < stateCount; i++ {
		upToIndex := int(states[i] * 100.0)
		likelihood := 0.0
		for j := lastIndex + 1; j <= upToIndex; j++ {
			likelihood += likelihoodTable[j]
		}
		lastIndex = upToIndex
		likelihoods[i] = likelihood
	}
	return likelihoods
}

func (h HMM) syntheticStateLikelihoods() []float64 {
	states := HMMStates()
	likelihoods := make([]float64, stateCount)
	residualLikelilhood := (1.0 - h.LowerProb - h.UpperProb) / float64(stateCount-2)
	likelihoods[0] = h.LowerProb
	likelihoods[len(likelihoods)-1] = h.UpperProb
	for i := 1; i < len(states)-1; i++ {
		likelihoods[i] = residualLikelilhood
	}
	return likelihoods
}

// EmissionProbability returns the probability of observing the given observation
// for each hidden state in 'states' (i.e. P(observation|state)).
func EmissionProbabilities(observation testhistory.CommitPosition) [stateCount]float64 {
	var results [stateCount]float64
	// nCr factor is the same for all states. As it is a constant factor,
	// there is no point including it in the observation probability, as
	// it will be fixed in state renormalisation.
	for i, failureRate := range states {
		// failureRate ^ unexpectedResults * (1.0 - failureRate) ^ expectedResults
		results[i] = math.Pow(failureRate, float64(observation.HasUnexpectedCount)) *
			math.Pow(1.0-failureRate, float64(observation.TotalCount-observation.HasUnexpectedCount))
	}
	return results
}

type HMM struct {
	LowerProb             float64
	UpperProb             float64
	TransitionProbability float64
	UseRealLikelihoods    bool
}

type ViterbiPath struct {
	// The probability of the the most likely path so far.
	probability float64
	// The previous state in the most likely path so far.
	// These are indexes into the state list.
	previousStateIndex int
}

// HMMInstance can be used to model a test history using a
// hidden markov model.
// It contains pre-allocated datastructures to be re-used
// between method calls, to reduce GC overhead. As such,
// methods on this instance may only be called from one
// thread at a time.
type HMMInstance struct {
	HMM
	initialStateLikelihoods []float64
	// Used in the Viterbi algorithm.
	// optimalPaths[i][t] is the optimal path assuming
	// the state at observation t is state i (x*_t = s_i).
	optimalPaths [stateCount][]ViterbiPath
}

func (h HMM) Instantiate() *HMMInstance {
	var optimalPaths [stateCount][]ViterbiPath
	for i := 0; i < stateCount; i++ {
		optimalPaths[i] = make([]ViterbiPath, 300)
	}
	initialStateLikelihoods := h.syntheticStateLikelihoods()
	if h.UseRealLikelihoods {
		initialStateLikelihoods = realStateLikelihoods()
	}
	return &HMMInstance{HMM: h, optimalPaths: optimalPaths, initialStateLikelihoods: initialStateLikelihoods}
}

// MostLikelyPath returns the most likely path of hidden states (i.e. underlying flakiness rates)
// that explains the given commit history. One hidden state index is returned for each
// commit position. This is the state that is believed to produce the observations at that
// position.
//
// This method is implemented using the Viterbi algorithm:
// https://en.wikipedia.org/wiki/Viterbi_algorithm
func (h *HMMInstance) MostLikelyPath(commitPositions []testhistory.CommitPosition) []int {
	// S is the state space. Each state represents a flakiness rate.
	// X:
	// O: Observation space are the range of possible test results.
	// Y: Observations are the test results.

	emissionLikelihoods := EmissionProbabilities(commitPositions[0])
	for i, likelihood := range h.initialStateLikelihoods {
		// Resize to be as large as necessary.
		if len(h.optimalPaths[i]) < len(commitPositions) {
			h.optimalPaths[i] = make([]ViterbiPath, len(commitPositions))
		}
		h.optimalPaths[i][0] = ViterbiPath{
			probability:        likelihood * emissionLikelihoods[i],
			previousStateIndex: -1,
		}
	}
	h.normaliseAt(0)

	for t := 1; t < len(commitPositions); t++ {
		emissionLikelihoods := EmissionProbabilities(commitPositions[t])

		// Computes for each state i:
		// - argmax_k(optimalPaths[k, t-1] * T_ki * O_{it})
		// - max_k(optimalPaths[k, t-1] * T_ki * O_{it})
		// i.e. for each state i, the previous state k (and associated
		// probability) that maximises the probability of being in state i
		// at step t and observing what we observed at step t from state i.
		//
		// We use the following simplifications:
		// - The probability of observing what we did
		//   from state i is the same regardless of the
		//   previous state, so this can be taken out of the
		//   max_k and argmax_k.
		// - The probability of transitioning from state k
		//   to state i has a simple structure:
		//   for k == i, it is ((1.0 - TransitionProbability) + (initialStateLikelihoods[i] * TransitionProbability))
		//   and initialStateLikelihoods[k] * TransitionProbability otherwise.
		//
		//   In practice, this means for a given state i,
		//   argmax_k will either yield i (the current state)
		//   or another state, but that other state will
		//   be the same other state for all values of i.
		// We can use these properties to reduce the complexity
		// of this inner loop from O(S^2) where S is the number
		// of states (which is true for the general Viterbi) to
		// complexity O(S).
		// The overall calculation goes from O(T*S^2) to O(T*S),
		// where T is the number of commit positions.
		bestPriorProbabilityWithTransition := 0.0
		bestPriorWithTransitionStateIndex := -1
		for k := 0; k < stateCount; k++ {
			probability := h.optimalPaths[k][t-1].probability
			if probability >= bestPriorProbabilityWithTransition {
				bestPriorProbabilityWithTransition = probability
				bestPriorWithTransitionStateIndex = k
			}
		}

		for i := 0; i < stateCount; i++ {
			// Start by assuming coming from the same state is probability-maximising.
			bestPriorProbability := h.optimalPaths[i][t-1].probability * ((1.0 - h.TransitionProbability) + (h.TransitionProbability * h.initialStateLikelihoods[i]))
			bestPreviousStateIndex := i

			// Consider transitioning from another state to this state.
			alternativePriorProbability := bestPriorProbabilityWithTransition * h.TransitionProbability * h.initialStateLikelihoods[i]
			if alternativePriorProbability > bestPriorProbability {
				bestPriorProbability = alternativePriorProbability
				bestPreviousStateIndex = bestPriorWithTransitionStateIndex
			}

			h.optimalPaths[i][t] = ViterbiPath{
				probability:        bestPriorProbability * emissionLikelihoods[i],
				previousStateIndex: bestPreviousStateIndex,
			}
		}
		h.normaliseAt(t)
	}

	optimalEndStateProbability := 0.0
	optimalEndStateIndex := -1
	for i := 0; i < stateCount; i++ {
		probability := h.optimalPaths[i][len(commitPositions)-1].probability
		if probability > optimalEndStateProbability {
			optimalEndStateProbability = probability
			optimalEndStateIndex = i
		}
	}
	mostLikelyHiddenStateIndexes := make([]int, len(commitPositions))
	mostLikelyHiddenStateIndexes[len(commitPositions)-1] = optimalEndStateIndex
	if optimalEndStateIndex == -1 {
		panic("no optimal found")
	}

	for t := len(commitPositions) - 1; t > 0; t-- {
		previousMostLikelyStateIndex := h.optimalPaths[mostLikelyHiddenStateIndexes[t]][t].previousStateIndex
		mostLikelyHiddenStateIndexes[t-1] = previousMostLikelyStateIndex
	}
	return mostLikelyHiddenStateIndexes
}

func (v *HMMInstance) normaliseAt(t int) {
	sumProbability := 0.0
	for i := 0; i < stateCount; i++ {
		sumProbability += v.optimalPaths[i][t].probability
	}
	for i := 0; i < stateCount; i++ {
		v.optimalPaths[i][t].probability /= sumProbability
	}
}

// Posteriors returns the posterior probabilities of being in each hidden
// state at each commit position. Note that these posteriors are given
// without regard to the value of the hidden states at a given time.
//
// In particular, simply picking the most likely state in the given
// distribution at each timestep will yield something different to the
// most likely path, as the former does not consider the likelihood of
// transitioning from one state to another. To find the most likely path,
// use MostLikelyPath() instead.
//
// This method is implemented using the Forward-Backward algorithm.
// See https://en.wikipedia.org/wiki/Forward%E2%80%93backward_algorithm.
func (h HMM) Posteriors(commitPositions []testhistory.CommitPosition) [stateCount][]float64 {
	// Forward algorithm.
	// forward[i][t] Stores f^(0:t)(i), where t is the step (i.e.
	// one-based offset into commitPositions) and i is the index
	// of the state.
	//
	// forward[i][t] is also the value of P(X_t = x_i | o_1, o_2 .... o_t, pi_0)
	// that is, the likelihood the state at step t is x_i, given the
	// observations up to then, and the assume initial state
	// distribution pi_0.
	var forward [stateCount][]float64

	initialStateLikelihoods := h.syntheticStateLikelihoods()
	if h.UseRealLikelihoods {
		initialStateLikelihoods = realStateLikelihoods()
	}

	for i := 0; i < stateCount; i++ {
		forward[i] = make([]float64, len(commitPositions)+1)
		forward[i][0] = initialStateLikelihoods[i]
	}

	// scalingFactors[t-1] contains the value of c_t, where
	// t is a one-based offset into commitPositions.
	scalingFactors := make([]float64, len(commitPositions))

	for t := 1; t <= len(commitPositions); t++ {
		observation := commitPositions[t-1]

		// O_t, albeit just in a slice, not in diagonal matrix form.
		emissionProbabilities := EmissionProbabilities(observation)
		for i := 0; i < stateCount; i++ {
			// forward_0:t = forward_0:t-1 * T * O_t.
			// Our transition matrix can be simplified significantly as
			// each state has a 1.0 - TransitionProbability probability
			// for remaining in the current state, with TransitionProbability
			// chance to another state (or itself), apportioned according
			// to the initial state likelihoods.
			forward[i][t] = ((forward[i][t-1] * (1.0 - h.TransitionProbability)) + (initialStateLikelihoods[i] * h.TransitionProbability)) * emissionProbabilities[i]
		}

		// Renormalise state likelihoods to 1.0.
		var scalingFactor float64
		for j := 0; j < len(states); j++ {
			scalingFactor += forward[j][t]
		}
		scalingFactors[t-1] = scalingFactor
		for j := 0; j < len(states); j++ {
			forward[j][t] /= scalingFactor
		}
	}

	// Backward algorithm.
	// backwards[i][t] stores b^(t:T)(i) where t is the step (i.e. one-
	// based offset into commit positions), i is the zero-based index of
	// the state, and T is the total number of steps.
	//
	// b^(t:T)(i) is also the value of P(o_{t+1}, o_{t+2} ... o_{T} | X_t = x_i)
	// where o represents the observations, X_t the hidden state variable
	// representing the (unknown) state at time T, and x_i is the ith state.
	// That is, the probability of the future observations given we are in
	// state x_i at step t.
	var backwards [stateCount][]float64
	for i := 0; i < stateCount; i++ {
		backwards[i] = make([]float64, len(commitPositions)+1)
		backwards[i][len(commitPositions)] = 1.0
	}

	for t := len(commitPositions); t >= 1; t-- {
		observation := commitPositions[t-1]

		emissionProbabilities := EmissionProbabilities(observation)

		var otherStateTransition float64
		for i := 0; i < stateCount; i++ {
			// Multiply by the probability of the observation.
			value := emissionProbabilities[i] * backwards[i][t]
			backwards[i][t-1] = value
			otherStateTransition += initialStateLikelihoods[i] * value
		}
		for i := 0; i < stateCount; i++ {
			// Use a trick to speed up computation of the transition matrix.
			// We know a state wants to remain in its own state with probability
			// 99%, plus a 1% probability of transitioning to another state
			// (including itself) according to the initial state likelhoods.
			backwards[i][t-1] = (((1.0 - h.TransitionProbability) * backwards[i][t-1]) + (h.TransitionProbability * otherStateTransition)) / scalingFactors[t-1]
		}
	}

	// We could do multiple forward-backward iterations to refine our estimate
	// of the initial state probabilities (pi_0). But in this case, we are going
	// to assume they are roughly correct and calculate the posterior
	// probabilities of being in each state at each point in time.
	// Note that this is distinct from computing the most probable path, which
	// we need the Viterbi algorithm for.

	// posteriors[i][t] stores P(X_t = x_i | o_1, o_2, ... o_T, pi_0),
	// or the probability of being in state x_i at time t+1, given
	// all of the observations (T being the total number of observations)
	// and given the initial state probabilities (pi_0).
	var posteriors [stateCount][]float64
	for i := 0; i < stateCount; i++ {
		posteriors[i] = make([]float64, len(commitPositions))
		for t := 0; t < len(commitPositions); t++ {
			// t in the posteriors is zero-based, whereas in the
			// other arrays it is one-based.
			posteriors[i][t] = forward[i][t+1] * backwards[i][t+1]
		}
	}
	return posteriors
}
