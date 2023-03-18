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
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/analysis/internal/changepoints"
)

func TestConvertingToCommitPosition(t *testing.T) {
	Convey(`Convert to commit position`, t, func() {
		ib := changepoints.InputBuffer{
			HotBuffer: changepoints.History{
				Verdicts: []changepoints.PositionVerdict{
					{
						CommitPosition:   1000,
						IsSimpleExpected: true,
					},
					{
						CommitPosition:   1000,
						IsSimpleExpected: false,
						Details: changepoints.VerdictDetails{
							Runs: []changepoints.Run{
								{
									ExpectedResultCount:   1,
									UnexpectedResultCount: 2,
								},
							},
						},
					},
					{
						CommitPosition:   1004,
						IsSimpleExpected: false,
						Details: changepoints.VerdictDetails{
							Runs: []changepoints.Run{
								{
									ExpectedResultCount:   3,
									UnexpectedResultCount: 5,
								},
							},
						},
					},
				},
			},
			ColdBuffer: changepoints.History{
				Verdicts: []changepoints.PositionVerdict{
					{
						CommitPosition:   1000,
						IsSimpleExpected: false,
						Details: changepoints.VerdictDetails{
							Runs: []changepoints.Run{
								{
									ExpectedResultCount: 4,
								},
							},
						},
					},
					{
						CommitPosition:   1002,
						IsSimpleExpected: true,
					},
					{
						CommitPosition:   1003,
						IsSimpleExpected: false,
						Details: changepoints.VerdictDetails{
							Runs: []changepoints.Run{
								{
									ExpectedResultCount:   2,
									UnexpectedResultCount: 3,
								},
								{
									ExpectedResultCount:   1,
									UnexpectedResultCount: 2,
									IsDuplicate:           true,
								},
							},
						},
					},
				},
			},
		}

		commitPosition := ToCommitPositions(ib)
		So(commitPosition, ShouldResemble, []*CommitPosition{
			{
				Position:                         1000,
				VerdictCount:                     3,
				VerdictWithUnexpectedResultCount: 1,
				Verdicts: []Verdict{
					{
						ResultCount:           4,
						UnexpectedResultCount: 0,
					},
					{
						ResultCount:           1,
						UnexpectedResultCount: 0,
					},
					{
						ResultCount:           3,
						UnexpectedResultCount: 2,
					},
				},
			},
			{
				Position:                         1002,
				VerdictCount:                     1,
				VerdictWithUnexpectedResultCount: 0,
				Verdicts: []Verdict{
					{
						ResultCount:           1,
						UnexpectedResultCount: 0,
					},
				},
			},
			{
				Position:                         1003,
				VerdictCount:                     1,
				VerdictWithUnexpectedResultCount: 1,
				Verdicts: []Verdict{
					{
						ResultCount:           5,
						UnexpectedResultCount: 3,
					},
				},
			},
			{
				Position:                         1004,
				VerdictCount:                     1,
				VerdictWithUnexpectedResultCount: 1,
				Verdicts: []Verdict{
					{
						ResultCount:           8,
						UnexpectedResultCount: 5,
					},
				},
			},
		})
	})
}
