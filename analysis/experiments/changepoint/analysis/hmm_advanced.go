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

const primaryStateCount = 29

const retryStateCount = 29

// The states the HMM is modelling for the probability of failure on first try.
var primaryStates = HMMStates()

// The states the HMM is modelling for the probability of failure on retry.
var retryStates = HMMStates()

func PrimaryHMMStates() []float64 {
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
	if len(results) != primaryStateCount {
		panic(fmt.Sprintf("unexpected state count, got %v, want %v", len(results), primaryStateCount))
	}
	// 29 states
	return results
}

func (h AdvancedHMM) primaryStateLikelihoods() [primaryStateCount]float64 {
	states := PrimaryHMMStates()
	var likelihoods [primaryStateCount]float64
	residualLikelilhood := (1.0 - h.PrimaryLowerProb - h.PrimaryUpperProb) / float64(primaryStateCount-2)
	likelihoods[0] = h.PrimaryLowerProb
	likelihoods[len(likelihoods)-1] = h.PrimaryUpperProb
	for i := 1; i < len(states)-1; i++ {
		likelihoods[i] = residualLikelilhood
	}
	return likelihoods
}

func RetryHMMStates() []float64 {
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
	if len(results) != retryStateCount {
		panic(fmt.Sprintf("unexpected state count, got %v, want %v", len(results), retryStateCount))
	}
	// 29 states
	return results
}

func (h AdvancedHMM) retryStateLikelihoods() [retryStateCount]float64 {
	states := RetryHMMStates()
	var likelihoods [retryStateCount]float64
	residualLikelilhood := (1.0 - h.RetryLowerProb - h.RetryUpperProb) / float64(retryStateCount-2)
	likelihoods[0] = h.RetryLowerProb
	likelihoods[len(likelihoods)-1] = h.RetryUpperProb
	for i := 1; i < len(states)-1; i++ {
		likelihoods[i] = residualLikelilhood
	}
	return likelihoods
}

// EmissionProbabilitiesAdvanced returns the probability of observing the given observation
// for each hidden state in 'states' (i.e. P(observation|state)).
func EmissionProbabilitiesAdvanced(observation testhistory.CommitPosition) (primary [primaryStateCount]float64, retry [retryStateCount]float64) {
	// var results [stateCount]float64
	// nCr factor is the same for all states. As it is a constant factor,
	// there is no point including it in the observation probability, as
	// it will be fixed in state renormalisation.
	for i, failureRate := range primaryStates {
		// failureRate ^ unexpectedResults * (1.0 - failureRate) ^ expectedResults
		primary[i] = math.Pow(failureRate, float64(observation.HasUnexpectedCount)) *
			math.Pow(1.0-failureRate, float64(observation.TotalCount-observation.HasUnexpectedCount))
	}
	for i, failureRate := range retryStates {
		numberOfRetries := 0
		numberOfFailOnRetry := 0
		for _, v := range observation.Verdicts {
			if v.ResultCount > 1 {
				numberOfRetries += 1
				if v.ResultCount == v.UnexpectedResultCount {
					numberOfFailOnRetry += 1
				}
			}
		}
		// failureRate ^ unexpectedResults * (1.0 - failureRate) ^ expectedResults
		retry[i] = math.Pow(failureRate, float64(numberOfFailOnRetry)) *
			math.Pow(1.0-failureRate, float64(numberOfRetries-numberOfFailOnRetry))
	}
	return primary, retry
}

type AdvancedHMM struct {
	PrimaryLowerProb             float64
	PrimaryUpperProb             float64
	PrimaryTransitionProbability float64
	RetryLowerProb               float64
	RetryUpperProb               float64
	RetryTransitionProbability   float64
}

// AdvancedHMMInstance can be used to model a test history using a
// hidden markov model.
// It contains pre-allocated datastructures to be re-used
// between method calls, to reduce GC overhead. As such,
// methods on this instance may only be called from one
// thread at a time.
type AdvancedHMMInstance struct {
	AdvancedHMM
	primaryInitialStateLikelihoods [primaryStateCount]float64
	retryInitialStateLikelihoods   [retryStateCount]float64
	// Used in the Viterbi algorithm.
	// optimalPaths[i][t] is the optimal path assuming
	// the state at observation t is state i (x*_t = s_i).
	primaryOptimalPaths [primaryStateCount][]ViterbiPath
	retryOptimalPaths   [retryStateCount][]ViterbiPath
}

func (h AdvancedHMM) Instantiate() *AdvancedHMMInstance {
	return &AdvancedHMMInstance{
		AdvancedHMM:                    h,
		primaryInitialStateLikelihoods: h.primaryStateLikelihoods(),
		retryInitialStateLikelihoods:   h.retryStateLikelihoods(),
	}
}

type HiddenStateRef struct {
	// The index into the list of states for modelling failure on first try.
	PrimaryIndex int
	// The index into the list of states for modelling failure on retry.
	RetryIndex int
}

// MostLikelyPath returns the most likely path of hidden states (i.e. underlying flakiness rates)
// that explains the given commit history. One hidden state index is returned for each
// commit position. This is the state that is believed to produce the observations at that
// position.
//
// This method is implemented using the Viterbi algorithm:
// https://en.wikipedia.org/wiki/Viterbi_algorithm
func (h *AdvancedHMMInstance) MostLikelyPath(commitPositions []testhistory.CommitPosition) []HiddenStateRef {
	// S is the state space. Each state represents a flakiness rate.
	// X:
	// O: Observation space are the range of possible test results.
	// Y: Observations are the test results.

	primaryEmissionLikelihoods, retryEmissionLikelihoods := EmissionProbabilitiesAdvanced(commitPositions[0])
	for i, likelihood := range h.primaryInitialStateLikelihoods {
		// Resize to be as large as necessary.
		if len(h.primaryOptimalPaths[i]) < len(commitPositions) {
			h.primaryOptimalPaths[i] = make([]ViterbiPath, len(commitPositions))
		}
		h.primaryOptimalPaths[i][0] = ViterbiPath{
			probability:        likelihood * primaryEmissionLikelihoods[i],
			previousStateIndex: -1,
		}
	}
	for i, likelihood := range h.retryInitialStateLikelihoods {
		// Resize to be as large as necessary.
		if len(h.retryOptimalPaths[i]) < len(commitPositions) {
			h.retryOptimalPaths[i] = make([]ViterbiPath, len(commitPositions))
		}
		h.retryOptimalPaths[i][0] = ViterbiPath{
			probability:        likelihood * retryEmissionLikelihoods[i],
			previousStateIndex: -1,
		}
	}

	h.normaliseAt(0)

	for t := 1; t < len(commitPositions); t++ {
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
		primaryEmissionLikelihoods, retryEmissionLikelihoods := EmissionProbabilitiesAdvanced(commitPositions[t])

		// Failure on first try.
		{
			bestPriorProbabilityWithTransition := 0.0
			bestPriorWithTransitionStateIndex := -1
			for k := 0; k < primaryStateCount; k++ {
				probability := h.primaryOptimalPaths[k][t-1].probability
				if probability >= bestPriorProbabilityWithTransition {
					bestPriorProbabilityWithTransition = probability
					bestPriorWithTransitionStateIndex = k
				}
			}

			for i := 0; i < primaryStateCount; i++ {
				// Start by assuming coming from the same state is probability-maximising.
				bestPriorProbability := h.primaryOptimalPaths[i][t-1].probability * ((1.0 - h.PrimaryTransitionProbability) + (h.PrimaryTransitionProbability * h.primaryInitialStateLikelihoods[i]))
				bestPreviousStateIndex := i

				// Consider transitioning from another state to this state.
				alternativePriorProbability := bestPriorProbabilityWithTransition * h.PrimaryTransitionProbability * h.primaryInitialStateLikelihoods[i]
				if alternativePriorProbability > bestPriorProbability {
					bestPriorProbability = alternativePriorProbability
					bestPreviousStateIndex = bestPriorWithTransitionStateIndex
				}

				h.primaryOptimalPaths[i][t] = ViterbiPath{
					probability:        bestPriorProbability * primaryEmissionLikelihoods[i],
					previousStateIndex: bestPreviousStateIndex,
				}
			}
		}
		// Failure on retry.
		{
			bestPriorProbabilityWithTransition := 0.0
			bestPriorWithTransitionStateIndex := -1
			for k := 0; k < retryStateCount; k++ {
				probability := h.retryOptimalPaths[k][t-1].probability
				if probability >= bestPriorProbabilityWithTransition {
					bestPriorProbabilityWithTransition = probability
					bestPriorWithTransitionStateIndex = k
				}
			}

			for i := 0; i < retryStateCount; i++ {
				// Start by assuming coming from the same state is probability-maximising.
				bestPriorProbability := h.retryOptimalPaths[i][t-1].probability * ((1.0 - h.RetryTransitionProbability) + (h.RetryTransitionProbability * h.retryInitialStateLikelihoods[i]))
				bestPreviousStateIndex := i

				// Consider transitioning from another state to this state.
				alternativePriorProbability := bestPriorProbabilityWithTransition * h.RetryTransitionProbability * h.retryInitialStateLikelihoods[i]
				if alternativePriorProbability > bestPriorProbability {
					bestPriorProbability = alternativePriorProbability
					bestPreviousStateIndex = bestPriorWithTransitionStateIndex
				}

				h.retryOptimalPaths[i][t] = ViterbiPath{
					probability:        bestPriorProbability * retryEmissionLikelihoods[i],
					previousStateIndex: bestPreviousStateIndex,
				}
			}
		}

		h.normaliseAt(t)
	}

	primaryOptimalEndStateProbability := 0.0
	primaryOptimalEndStateIndex := -1
	for i := 0; i < primaryStateCount; i++ {
		probability := h.primaryOptimalPaths[i][len(commitPositions)-1].probability
		if probability > primaryOptimalEndStateProbability {
			primaryOptimalEndStateProbability = probability
			primaryOptimalEndStateIndex = i
		}
	}
	if primaryOptimalEndStateIndex == -1 {
		panic("no optimal first state found")
	}

	retryOptimalEndStateProbability := 0.0
	retryOptimalEndStateIndex := -1
	for i := 0; i < retryStateCount; i++ {
		probability := h.retryOptimalPaths[i][len(commitPositions)-1].probability
		if probability > retryOptimalEndStateProbability {
			retryOptimalEndStateProbability = probability
			retryOptimalEndStateIndex = i
		}
	}
	if retryOptimalEndStateIndex == -1 {
		panic("no optimal retry state found")
	}

	mostLikelyHiddenStateIndexes := make([]HiddenStateRef, len(commitPositions))
	mostLikelyHiddenStateIndexes[len(commitPositions)-1] = HiddenStateRef{
		PrimaryIndex: primaryOptimalEndStateIndex,
		RetryIndex:   retryOptimalEndStateIndex,
	}

	for t := len(commitPositions) - 1; t > 0; t-- {
		currentStates := mostLikelyHiddenStateIndexes[t]

		primaryPreviousMostLikelyStateIndex := h.primaryOptimalPaths[currentStates.PrimaryIndex][t].previousStateIndex
		retryPreviousMostLikelyStateIndex := h.retryOptimalPaths[currentStates.RetryIndex][t].previousStateIndex

		if primaryPreviousMostLikelyStateIndex != currentStates.PrimaryIndex ||
			retryPreviousMostLikelyStateIndex != currentStates.RetryIndex {
			// We are transitioning states!
			// Find the most likely previous states for both dimensions.

			bestPrimaryIndex := -1
			bestPrimaryProbability := 0.0
			for i := 0; i < primaryStateCount; i++ {
				p := h.primaryOptimalPaths[i][t-1].probability
				if p > bestPrimaryProbability {
					bestPrimaryProbability = p
					bestPrimaryIndex = i
				}
			}

			bestRetryIndex := -1
			bestRetryProbability := 0.0
			for i := 0; i < retryStateCount; i++ {
				p := h.retryOptimalPaths[i][t-1].probability
				if p > bestRetryProbability {
					bestRetryProbability = p
					bestRetryIndex = i
				}
			}

			if primaryPreviousMostLikelyStateIndex != currentStates.PrimaryIndex {
				if primaryPreviousMostLikelyStateIndex != bestPrimaryIndex {
					panic("logic error: mismatch on most likely previous primary state")
				}
			}
			primaryPreviousMostLikelyStateIndex = bestPrimaryIndex

			if retryPreviousMostLikelyStateIndex != currentStates.RetryIndex {
				if retryPreviousMostLikelyStateIndex != bestRetryIndex {
					panic("logic error: mismatch on most likely previous retry state")
				}
			}
			retryPreviousMostLikelyStateIndex = bestRetryIndex
		}

		mostLikelyHiddenStateIndexes[t-1] = HiddenStateRef{
			PrimaryIndex: primaryPreviousMostLikelyStateIndex,
			RetryIndex:   retryPreviousMostLikelyStateIndex,
		}
	}
	return mostLikelyHiddenStateIndexes
}

func (v *AdvancedHMMInstance) normaliseAt(t int) {
	{
		sumProbability := 0.0
		for i := 0; i < stateCount; i++ {
			sumProbability += v.primaryOptimalPaths[i][t].probability
		}
		for i := 0; i < stateCount; i++ {
			v.primaryOptimalPaths[i][t].probability /= sumProbability
		}
	}
	{
		sumProbability := 0.0
		for i := 0; i < stateCount; i++ {
			sumProbability += v.retryOptimalPaths[i][t].probability
		}
		for i := 0; i < stateCount; i++ {
			v.retryOptimalPaths[i][t].probability /= sumProbability
		}
	}
}
