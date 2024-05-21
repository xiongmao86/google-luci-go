// Copyright 2024 The LUCI Authors.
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

package analyzer

import (
	"testing"
	"time"

	"go.chromium.org/luci/analysis/internal/changepoints/inputbuffer"
	cpb "go.chromium.org/luci/analysis/internal/changepoints/proto"
	"go.chromium.org/luci/analysis/internal/changepoints/testvariantbranch"
	pb "go.chromium.org/luci/analysis/proto/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestAnalyzer(t *testing.T) {
	Convey("Confidence Interval For ChangePoints", t, func() {

		var a Analyzer

		variant := &pb.Variant{
			Def: map[string]string{
				"k": "v",
			},
		}

		sourceRef := &pb.SourceRef{
			System: &pb.SourceRef_Gitiles{
				Gitiles: &pb.GitilesRef{
					Host:    "host",
					Project: "proj",
					Ref:     "ref",
				},
			},
		}

		row1 := &testvariantbranch.Entry{
			Project:     "chromium",
			TestID:      "test_id_1",
			VariantHash: "variant_hash_1",
			RefHash:     []byte("refhash1"),
			Variant:     variant,
			SourceRef:   sourceRef,
			InputBuffer: &inputbuffer.Buffer{
				HotBufferCapacity: 10,
				HotBuffer: inputbuffer.History{
					Runs: []inputbuffer.Run{
						{
							CommitPosition: 1,
							Hour:           time.Unix(1000*3600, 0),
							Expected:       inputbuffer.ResultCounts{},
						},
					},
				},
			},
		}

		row2 := &RowInput{
			TestVariantBranch: &testvariantbranch.Entry{
				Project:     "chromium",
				TestID:      "test_id_2",
				VariantHash: "variant_hash_2",
				RefHash:     []byte("refhash2"),
				Variant:     variant,
				SourceRef:   sourceRef,
				InputBuffer: &inputbuffer.Buffer{},
				FinalizedSegments: &cpb.Segments{
					Segments: []*cpb.Segment{
						{
							State:               cpb.SegmentState_FINALIZED,
							HasStartChangepoint: false,
							StartPosition:       1,
							StartHour:           timestamppb.New(time.Unix(7000*3600, 0)),
							EndPosition:         10,
							EndHour:             timestamppb.New(time.Unix(8000*3600, 0)),
							// Less than 90 days ago
							MostRecentUnexpectedResultHour: timestamppb.New(time.Unix(9000*3600, 0)),
							FinalizedCounts: &cpb.Counts{
								TotalSourceVerdicts:            3,
								UnexpectedSourceVerdicts:       2,
								FlakySourceVerdicts:            1,
								TotalRuns:                7,
								UnexpectedUnretriedRuns:  6,
								UnexpectedAfterRetryRuns: 5,
								FlakyRuns:                4,
								TotalResults:             9,
								UnexpectedResults:        8,
							},
						},
						{
							State:                        cpb.SegmentState_FINALIZED,
							HasStartChangepoint:          true,
							StartPosition:                11,
							StartHour:                    timestamppb.New(time.Unix(7000*3600, 0)),
							StartPositionLowerBound_99Th: 9,
							StartPositionUpperBound_99Th: 13,
							EndPosition:                  20,
							EndHour:                      timestamppb.New(time.Unix(8000*3600, 0)),
							FinalizedCounts: &cpb.Counts{
								TotalSourceVerdicts: 5,
							},
						},
					},
				},
				FinalizingSegment: &cpb.Segment{
					State:                          cpb.SegmentState_FINALIZING,
					HasStartChangepoint:            true,
					StartPosition:                  21,
					EndPosition:                    30,
					StartHour:                      timestamppb.New(time.Unix(7000*3600, 0)),
					StartPositionLowerBound_99Th:   19,
					StartPositionUpperBound_99Th:   23,
					EndHour:                        timestamppb.New(time.Unix(8000*3600, 0)),
					MostRecentUnexpectedResultHour: timestamppb.New(time.Unix(9000*3600, 0)),
					FinalizedCounts: &cpb.Counts{
						TotalSourceVerdicts:            4,
						UnexpectedSourceVerdicts:       3,
						FlakySourceVerdicts:            1,
						TotalRuns:                6,
						UnexpectedUnretriedRuns:  3,
						UnexpectedAfterRetryRuns: 2,
						FlakyRuns:                5,
						TotalResults:             10,
						UnexpectedResults:        9,
						PartialSourceVerdict: &cpb.PartialSourceVerdict{
							CommitPosition: 30,
						},
					},
				},
			},
		}

		row3 := &RowInput{
			TestVariantBranch: &testvariantbranch.Entry{
				Project:     "chromium",
				TestID:      "test_id_3",
				VariantHash: "variant_hash_3",
				RefHash:     []byte("refhash3"),
				Variant:     variant,
				SourceRef:   sourceRef,
				InputBuffer: &inputbuffer.Buffer{},
			},
			InputBufferSegments: []*inputbuffer.Segment{
				{
					HasStartChangepoint:         true,
					StartPosition:               1,
					StartPositionLowerBound99Th: 1,
					StartPositionUpperBound99Th: 3,
					EndPosition:                 6,
					StartHour:                   timestamppb.New(time.Unix(3600, 0)),
					EndHour:                     timestamppb.New(time.Unix(6*3600, 0)),
					// More than 90 days ago.
					MostRecentUnexpectedResultHourAllVerdicts: timestamppb.New(time.Unix(7000*3600, 0)),
					Counts: &cpb.Counts{
						TotalResults:      9,
						UnexpectedResults: 4,
					},
				},
			},
		}
	})
}
