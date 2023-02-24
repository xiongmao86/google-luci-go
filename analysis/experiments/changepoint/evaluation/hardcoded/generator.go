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

package hardcoded

import (
	"go.chromium.org/luci/analysis/experiments/changepoint/testhistory"
)

type HardcodedScenario struct {
	// The number of passes to prepend to the scenario.
	LeadingPasses int
	// The sequence of passes and failures to follow.
	// The only valid characters in this string are "F" (for failure)
	// and "P" (for pass).
	Sequence string
	// The number of passes to postpend to the scenario.
	TrailingPasses int
}

func (m HardcodedScenario) Generate() testhistory.TestHistory {
	var result testhistory.TestHistory
	result.TestID = "FakeTestID"
	result.Host = "FakeHost"
	result.Project = "FakeProject"
	result.Ref = "FakeRef"
	result.VariantHash = "FakeVariantHash"

	index := 0
	for i := 0; i < m.LeadingPasses; i++ {
		index++
		hasFailure := false
		cp := newCommitPosition(index, hasFailure)
		result.CommitPositions = append(result.CommitPositions, cp)
	}
	for _, r := range m.Sequence {
		index++
		cp := newCommitPosition(index, r == 'F')
		result.CommitPositions = append(result.CommitPositions, cp)
	}
	for i := 0; i < m.TrailingPasses; i++ {
		index++
		hasFailure := false
		cp := newCommitPosition(index, hasFailure)
		result.CommitPositions = append(result.CommitPositions, cp)
	}
	return result
}

func newCommitPosition(position int, hasFailure bool) testhistory.CommitPosition {
	var result testhistory.CommitPosition

	result.Position = position
	result.TotalCount = 1
	if hasFailure {
		result.HasUnexpectedCount = 1
	} else {
		result.HasUnexpectedCount = 0
	}

	var verdict testhistory.Verdict
	verdict.ResultCount = 1
	if hasFailure {
		verdict.UnexpectedResultCount = 1
	} else {
		verdict.UnexpectedResultCount = 0
	}
	result.Verdicts = []testhistory.Verdict{verdict}
	return result
}
