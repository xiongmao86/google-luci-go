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

package bqexporter

import (
	"context"
	"encoding/hex"
	"testing"
	"time"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/analysis/internal/changepoints/inputbuffer"
	tvbr "go.chromium.org/luci/analysis/internal/changepoints/testvariantbranch"
	bqpb "go.chromium.org/luci/analysis/proto/bq"
	pb "go.chromium.org/luci/analysis/proto/v1"
	"go.chromium.org/luci/common/clock/testclock"
	. "go.chromium.org/luci/common/testing/assertions"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestBQExporter(t *testing.T) {
	Convey(`Export test variant branches`, t, func() {
		ctx := context.Background()
		ctx, _ = testclock.UseTime(ctx, time.Unix(3600, 0))
		client := NewFakeClient()
		exporter := NewExporter(client)

		// Create row input data.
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

		row1 := &RowInput{
			TestVariantBranch: &tvbr.TestVariantBranch{
				Project:     "chromium",
				TestID:      "test_id_1",
				VariantHash: "variant_hash_1",
				RefHash:     []byte("refhash1"),
				Variant:     variant,
				SourceRef:   sourceRef,
				InputBuffer: &inputbuffer.Buffer{},
			},
			InputBufferSegments: []*inputbuffer.Segment{
				{
					HasStartChangepoint:         false,
					StartPosition:               1,
					StartPositionLowerBound99Th: 1,
					StartPositionUpperBound99Th: 3,
					EndPosition:                 6,
					StartHour:                   timestamppb.New(time.Unix(3600, 0)),
					EndHour:                     timestamppb.New(time.Unix(6*3600, 0)),
					Counts: &pb.Counts{
						TotalResults: 9,
					},
				},
			},
		}

		ris := []*RowInput{row1}
		err := exporter.ExportTestVariantBranches(ctx, ris)
		So(err, ShouldBeNil)
		rows := client.Insertions
		So(len(rows), ShouldEqual, 1)

		// Asserts the rows.
		So(rows[0], ShouldResembleProto, &bqpb.TestVariantBranchRow{
			Project:     "chromium",
			TestId:      "test_id_1",
			VariantHash: "variant_hash_1",
			RefHash:     hex.EncodeToString([]byte("refhash1")),
			Variant:     "{\"k\":\"v\"}",
			Ref:         sourceRef,
			Version:     timestamppb.New(time.Unix(3600, 0)),
			Segments: []*bqpb.Segment{
				{
					HasStartChangepoint:          false,
					StartPosition:                1,
					StartPositionLowerBound_99Th: 1,
					StartPositionUpperBound_99Th: 3,
					EndPosition:                  6,
					StartHour:                    timestamppb.New(time.Unix(3600, 0)),
					EndHour:                      timestamppb.New(time.Unix(6*3600, 0)),
					Counts: &bqpb.Segment_Counts{
						TotalResults: 9,
					},
				},
			},
		})
	})
}
