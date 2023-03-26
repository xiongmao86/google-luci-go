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

package changepoints

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	. "github.com/smartystreets/goconvey/convey"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/analysis/internal/changepoints/inputbuffer"
	changepointspb "go.chromium.org/luci/analysis/internal/changepoints/proto"
	"go.chromium.org/luci/analysis/internal/changepoints/testutil"
)

func TestBreakIntoSegments(t *testing.T) {
	Convey("Break into segments", t, func() {
		Convey("No changepoint, no output buffer, no overflow", func() {
			var (
				positions     = []int{1, 2, 3, 4, 5, 6}
				total         = []int{1, 2, 1, 2, 1, 2}
				hasUnexpected = []int{0, 1, 0, 2, 0, 0}
			)
			tvb, history := genTestVariantBranch(10, 200, positions, total, hasUnexpected)

			cps := []int{}
			sws := BreakToSegments(tvb, history, cps)
			So(len(sws), ShouldEqual, 1)
			diff := cmp.Diff(sws[0], &SegmentWrapper{
				StartIndex: 0,
				EndIndex:   5,
				Segment: &changepointspb.Segment{
					State:               changepointspb.SegmentState_ACTIVE,
					HasStartChangepoint: false,
					StartPosition:       1,
					EndPosition:         6,
					EndHour:             timestamppb.New(time.Unix(6*3600, 0)),
					MostRecentUnexpectedResultHourAllVerdicts: timestamppb.New(time.Unix(4*3600, 0)),
					Counts: &changepointspb.Counts{
						TotalResults:            9,
						UnexpectedResults:       3,
						TotalRuns:               9,
						UnexpectedUnretriedRuns: 3,
						TotalVerdicts:           6,
						FlakyVerdicts:           1,
						UnexpectedVerdicts:      1,
					},
				},
			}, cmp.Comparer(proto.Equal))
			So(diff, ShouldEqual, "")
		})

		Convey("No changepoint, no output buffer, no overflow, with retries", func() {
			var (
				positions            = []int{1, 2, 3, 4, 5, 6}
				total                = []int{1, 2, 1, 2, 1, 2}
				hasUnexpected        = []int{0, 1, 0, 2, 0, 0}
				retries              = []int{0, 1, 0, 2, 0, 0}
				unexpectedAfterRetry = []int{0, 0, 0, 2, 0, 0}
			)
			tvb, history := genTestVariantBranchWithRetries(10, 200, positions, total, hasUnexpected, retries, unexpectedAfterRetry)

			cps := []int{}
			sws := BreakToSegments(tvb, history, cps)
			So(len(sws), ShouldEqual, 1)
			diff := cmp.Diff(sws[0], &SegmentWrapper{
				StartIndex: 0,
				EndIndex:   5,
				Segment: &changepointspb.Segment{
					State:               changepointspb.SegmentState_ACTIVE,
					HasStartChangepoint: false,
					StartPosition:       1,
					EndPosition:         6,
					EndHour:             timestamppb.New(time.Unix(6*3600, 0)),
					MostRecentUnexpectedResultHourAllVerdicts: timestamppb.New(time.Unix(4*3600, 0)),
					Counts: &changepointspb.Counts{
						TotalResults:             12,
						UnexpectedResults:        5,
						TotalRuns:                9,
						FlakyRuns:                1,
						UnexpectedAfterRetryRuns: 2,
						TotalVerdicts:            6,
						FlakyVerdicts:            1,
						UnexpectedVerdicts:       1,
					},
				},
			}, cmp.Comparer(proto.Equal))
			So(diff, ShouldEqual, "")
		})

		Convey("Changepoint, output buffer, overflow", func() {
			// Position from 100 -> 2199
			tvb, history := genSimpleTestVariantBranch(100, 2000, 2100, 100)
			tvb.FinalizingSegment = &changepointspb.Segment{
				State:                          changepointspb.SegmentState_FINALIZING,
				HasStartChangepoint:            false,
				StartPosition:                  78,
				StartHour:                      timestamppb.New(time.Unix(78*3600, 0)),
				MostRecentUnexpectedResultHour: timestamppb.New(time.Unix(80*3600, 0)),
				FinalizedCounts: &changepointspb.Counts{
					TotalResults:  5,
					TotalRuns:     5,
					TotalVerdicts: 5,
				},
			}
			cps := []int{10, 500, 1500}
			sws := BreakToSegments(tvb, history, cps)
			So(len(sws), ShouldEqual, 4)

			diff := cmp.Diff(sws[0], &SegmentWrapper{
				StartIndex:       0,
				EndIndex:         9,
				IsPartial:        true,
				ShouldBeEvicted:  true,
				EvictionEndIndex: 9,
				Segment: &changepointspb.Segment{
					State:               changepointspb.SegmentState_FINALIZED,
					HasStartChangepoint: false,
					StartPosition:       78,
					StartHour:           timestamppb.New(time.Unix(78*3600, 0)),
					EndPosition:         109,
					EndHour:             timestamppb.New(time.Unix(10*3600, 0)),
					Counts: &changepointspb.Counts{
						TotalResults:  15,
						TotalRuns:     15,
						TotalVerdicts: 15,
					},
					FinalizedCounts: &changepointspb.Counts{
						TotalResults:  15,
						TotalRuns:     15,
						TotalVerdicts: 15,
					},
					MostRecentUnexpectedResultHour:            timestamppb.New(time.Unix(80*3600, 0)),
					MostRecentUnexpectedResultHourAllVerdicts: timestamppb.New(time.Unix(80*3600, 0)),
				},
			}, cmp.Comparer(proto.Equal))
			So(diff, ShouldEqual, "")

			diff = cmp.Diff(sws[1], &SegmentWrapper{
				StartIndex:       10,
				EndIndex:         499,
				ShouldBeEvicted:  true,
				EvictionEndIndex: 499,
				Segment: &changepointspb.Segment{
					State:               changepointspb.SegmentState_FINALIZED,
					HasStartChangepoint: true,
					StartPosition:       110,
					StartHour:           timestamppb.New(time.Unix(11*3600, 0)),
					EndPosition:         599,
					EndHour:             timestamppb.New(time.Unix(500*3600, 0)),
					Counts: &changepointspb.Counts{
						TotalResults:  490,
						TotalRuns:     490,
						TotalVerdicts: 490,
					},
					FinalizedCounts: &changepointspb.Counts{
						TotalResults:  490,
						TotalRuns:     490,
						TotalVerdicts: 490,
					},
				},
			}, cmp.Comparer(proto.Equal))
			So(diff, ShouldEqual, "")

			diff = cmp.Diff(sws[2], &SegmentWrapper{
				StartIndex:      500,
				EndIndex:        1499,
				ShouldBeEvicted: false,
				Segment: &changepointspb.Segment{
					State:               changepointspb.SegmentState_FINALIZING,
					HasStartChangepoint: true,
					StartPosition:       600,
					StartHour:           timestamppb.New(time.Unix(501*3600, 0)),
					EndPosition:         1599,
					EndHour:             timestamppb.New(time.Unix(1500*3600, 0)),
					Counts: &changepointspb.Counts{
						TotalResults:  1000,
						TotalRuns:     1000,
						TotalVerdicts: 1000,
					},
					FinalizedCounts: &changepointspb.Counts{},
				},
			}, cmp.Comparer(proto.Equal))
			So(diff, ShouldEqual, "")

			diff = cmp.Diff(sws[3], &SegmentWrapper{
				StartIndex:      1500,
				EndIndex:        2099,
				ShouldBeEvicted: false,
				Segment: &changepointspb.Segment{
					State:               changepointspb.SegmentState_ACTIVE,
					HasStartChangepoint: true,
					StartPosition:       1600,
					StartHour:           timestamppb.New(time.Unix(1501*3600, 0)),
					EndPosition:         2199,
					EndHour:             timestamppb.New(time.Unix(2100*3600, 0)),
					Counts: &changepointspb.Counts{
						TotalResults:  600,
						TotalRuns:     600,
						TotalVerdicts: 600,
					},
				},
			}, cmp.Comparer(proto.Equal))
			So(diff, ShouldEqual, "")
		})

		Convey("Changepoint, partial eviction with some unexpected verdicts", func() {
			// Position from 1 -> 2100
			tvb, history := genSimpleTestVariantBranch(100, 2000, 2100, 1)
			// Set some unexpected results.
			unexpectedVerdict50 := inputbuffer.PositionVerdict{
				IsSimpleExpected: false,
				CommitPosition:   51,
				Hour:             time.Unix(50*3600, 0),
				Details: inputbuffer.VerdictDetails{
					Runs: []inputbuffer.Run{
						{
							UnexpectedResultCount: 1,
						},
					},
				},
			}
			unexpectedVerdict150 := inputbuffer.PositionVerdict{
				IsSimpleExpected: false,
				CommitPosition:   151,
				Hour:             time.Unix(150*3600, 0),
				Details: inputbuffer.VerdictDetails{
					Runs: []inputbuffer.Run{
						{
							UnexpectedResultCount: 1,
						},
					},
				},
			}

			history[50] = unexpectedVerdict50
			history[150] = unexpectedVerdict150
			tvb.InputBuffer.ColdBuffer.Verdicts = history

			// 2 segments: 1 finalizing, 1 active.
			cps := []int{1500}
			sws := BreakToSegments(tvb, history, cps)
			So(len(sws), ShouldEqual, 2)

			diff := cmp.Diff(sws[0], &SegmentWrapper{
				StartIndex:       0,
				EndIndex:         1499,
				IsPartial:        false,
				ShouldBeEvicted:  true,
				EvictionEndIndex: 99,
				Segment: &changepointspb.Segment{
					State:               changepointspb.SegmentState_FINALIZING,
					HasStartChangepoint: false,
					StartPosition:       1,
					EndPosition:         1500,
					EndHour:             timestamppb.New(time.Unix(1500*3600, 0)),
					Counts: &changepointspb.Counts{
						TotalResults:            1500,
						TotalRuns:               1500,
						TotalVerdicts:           1500,
						UnexpectedResults:       2,
						UnexpectedUnretriedRuns: 2,
						UnexpectedVerdicts:      2,
					},
					FinalizedCounts: &changepointspb.Counts{
						TotalResults:            100,
						TotalRuns:               100,
						TotalVerdicts:           100,
						UnexpectedResults:       1,
						UnexpectedUnretriedRuns: 1,
						UnexpectedVerdicts:      1,
					},
					MostRecentUnexpectedResultHour:            timestamppb.New(time.Unix(50*3600, 0)),
					MostRecentUnexpectedResultHourAllVerdicts: timestamppb.New(time.Unix(150*3600, 0)),
				},
			}, cmp.Comparer(proto.Equal))
			So(diff, ShouldEqual, "")

		})
	})
}

func genSimpleTestVariantBranch(hotCap int, coldCap int, verdictCount int, startPos int) (*TestVariantBranch, []inputbuffer.PositionVerdict) {
	positions := make([]int, verdictCount)
	total := make([]int, verdictCount)
	hasUnexpected := make([]int, verdictCount)
	for i := 0; i < verdictCount; i++ {
		positions[i] = i + startPos
		total[i] = 1
	}
	return genTestVariantBranch(hotCap, coldCap, positions, total, hasUnexpected)
}

func genTestVariantBranch(hotCap int, coldCap int, positions, total, hasUnexpected []int) (*TestVariantBranch, []inputbuffer.PositionVerdict) {
	history := testutil.Verdicts(positions, total, hasUnexpected)

	return &TestVariantBranch{
		InputBuffer: &inputbuffer.InputBuffer{
			HotBufferCapacity:  hotCap,
			ColdBufferCapacity: coldCap,
			HotBuffer:          inputbuffer.History{},
			ColdBuffer: inputbuffer.History{
				Verdicts: history,
			},
		},
	}, history
}

func genTestVariantBranchWithRetries(hotCap int, coldCap int, positions, total, hasUnexpected, retried, unexpectedAfterRetry []int) (*TestVariantBranch, []inputbuffer.PositionVerdict) {
	history := testutil.VerdictsWithRetries(positions, total, hasUnexpected, retried, unexpectedAfterRetry)

	return &TestVariantBranch{
		InputBuffer: &inputbuffer.InputBuffer{
			HotBufferCapacity:  hotCap,
			ColdBufferCapacity: coldCap,
			HotBuffer:          inputbuffer.History{},
			ColdBuffer: inputbuffer.History{
				Verdicts: history,
			},
		},
	}, history
}
