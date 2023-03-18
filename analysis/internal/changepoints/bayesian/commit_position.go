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

package bayesian

import (
	"go.chromium.org/luci/analysis/internal/changepoints"
)

// CommitPosition represents the test results for a given source commit.
// It is used as input for bayesian analysis.
type CommitPosition struct {
	// The commit position number.
	Position int
	// The number of verdicts with an unexpected test result.
	VerdictWithUnexpectedResultCount int
	// The total number of verdicts.
	VerdictCount int
	// The verdicts that were recorded at the commit position.
	Verdicts []Verdict
}

type Verdict struct {
	// The total number of test results that are part of the verdict.
	ResultCount int
	// The number of unexpected test results.
	UnexpectedResultCount int
}

func ToCommitPositions(ib changepoints.InputBuffer) []*CommitPosition {
	results := []*CommitPosition{}
	mergedBuffer := ib.MergeBuffer()
	// Verdicts in the merged buffer are sorted by commit position.
	for _, pv := range mergedBuffer {
		pos := pv.CommitPosition
		// If pos is different from the last commit position in results, it means
		// it is a new commit position.
		if len(results) == 0 || results[len(results)-1].Position != pos {
			results = append(results, &CommitPosition{
				Position: pos,
			})
		}
		last := results[len(results)-1]
		verdict := toVerdict(pv)
		last.Verdicts = append(last.Verdicts, verdict)
		last.VerdictCount++
		if verdict.UnexpectedResultCount > 0 {
			last.VerdictWithUnexpectedResultCount++
		}
	}
	return results
}

func toVerdict(pv changepoints.PositionVerdict) Verdict {
	if pv.IsSimpleExpected {
		return Verdict{
			ResultCount: 1,
		}
	}
	resultCount := 0
	unExpectedResultCount := 0
	for _, run := range pv.Details.Runs {
		if run.IsDuplicate {
			continue
		}
		unExpectedResultCount += run.UnexpectedResultCount
		resultCount += (run.ExpectedResultCount + run.UnexpectedResultCount)
	}
	return Verdict{
		ResultCount:           resultCount,
		UnexpectedResultCount: unExpectedResultCount,
	}
}

// retriesCount returns 2 number:
// - Number of retried verdicts.
// - Number of unexpected after retries verdicts.
func (cp CommitPosition) retriesCount() (int, int) {
	retried := 0
	unexpectedAfterRetried := 0
	for _, v := range cp.Verdicts {
		if v.ResultCount > 1 {
			retried += 1
			if v.ResultCount == v.UnexpectedResultCount {
				unexpectedAfterRetried += 1
			}
		}
	}
	return retried, unexpectedAfterRetried
}
