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

package generator

import (
	"math/rand"

	"go.chromium.org/luci/analysis/experiments/changepoint/testhistory"
)

type Segment struct {
	Size               int
	FirstFailureRate   float64
	FailureOnRetryRate float64
}

type Scenario struct {
	Name     string
	Segments []Segment

	// How often a test result is retried on failure. (Percent.)
	RetryOnFailureRate float64
}

func (m Scenario) Generate(seed int) testhistory.TestHistory {
	var result testhistory.TestHistory
	result.TestID = m.Name
	result.Host = "FakeHost"
	result.Project = "FakeProject"
	result.Ref = "FakeRef"
	result.VariantHash = "FakeVariantHash"

	source := rand.New(rand.NewSource(int64(seed)))

	index := 0
	for _, segment := range m.Segments {
		for i := 0; i < segment.Size; i++ {
			var cp testhistory.CommitPosition
			index++
			cp.Position = index
			cp.TotalCount = 1

			var verdict testhistory.Verdict

			hasFirstFailure := source.Float64() <= segment.FirstFailureRate
			if hasFirstFailure {
				cp.HasUnexpectedCount = 1

				hasRetry := source.Float64() <= m.RetryOnFailureRate
				if hasRetry {
					verdict.ResultCount = 2
					hasFailureAfterRetries := source.Float64() <= segment.FailureOnRetryRate
					if hasFailureAfterRetries {
						verdict.UnexpectedResultCount = 2
					} else {
						verdict.UnexpectedResultCount = 1
					}
				}
			} else {
				cp.HasUnexpectedCount = 0

				verdict.ResultCount = 1
				verdict.UnexpectedResultCount = 0
			}
			cp.Verdicts = []testhistory.Verdict{verdict}

			result.CommitPositions = append(result.CommitPositions, cp)
		}
	}
	return result
}
