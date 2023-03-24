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
			history := testutil.Verdicts(positions, total, hasUnexpected)

			tvb := &TestVariantBranch{
				InputBuffer: &inputbuffer.InputBuffer{
					HotBufferCapacity:  10,
					ColdBufferCapacity: 200,
					HotBuffer:          inputbuffer.History{},
					ColdBuffer: inputbuffer.History{
						Verdicts: history,
					},
				},
			}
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
	})
}

// func testVariantBranch(hotCap int, coldCap int, )
