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

package rpc

import (
	"encoding/hex"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/analysis/internal/changepoints/inputbuffer"
	changepointspb "go.chromium.org/luci/analysis/internal/changepoints/proto"
	tvbr "go.chromium.org/luci/analysis/internal/changepoints/testvariantbranch"
	"go.chromium.org/luci/analysis/internal/testutil"
	analysispb "go.chromium.org/luci/analysis/proto/v1"
	. "go.chromium.org/luci/common/testing/assertions"
	"go.chromium.org/luci/resultdb/rdbperms"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestTestVariantAnalysesServer(t *testing.T) {
	Convey("TestVariantAnalysesServer", t, func() {
		ctx := testutil.IntegrationTestContext(t)

		ctx = auth.WithState(ctx, &authtest.FakeState{
			Identity: "user:someone@example.com",
			IdentityPermissions: []authtest.RealmPermission{
				{
					Realm:      "project:realm",
					Permission: rdbperms.PermListTestResults,
				},
			},
		})

		server := NewTestVariantAnalysesServer()

		Convey("invalid request", func() {
			req := &analysispb.GetTestVariantAnalysisRequest{
				Project: "a",
			}
			res, err := server.Get(ctx, req)
			So(err, ShouldNotBeNil)
			So(err, ShouldHaveGRPCStatus, codes.InvalidArgument)
			So(res, ShouldBeNil)
		})

		Convey("permission denied", func() {
			req := &analysispb.GetTestVariantAnalysisRequest{
				Project:     "project_1",
				TestId:      "test_id",
				VariantHash: "variant_hash",
				RefHash:     "1234",
			}
			res, err := server.Get(ctx, req)
			So(err, ShouldNotBeNil)
			So(err, ShouldHaveGRPCStatus, codes.PermissionDenied)
			So(res, ShouldBeNil)
		})

		Convey("not found", func() {
			req := &analysispb.GetTestVariantAnalysisRequest{
				Project:     "project",
				TestId:      "test_id_1",
				VariantHash: "variant_hash",
				RefHash:     "1234",
			}
			res, err := server.Get(ctx, req)
			So(err, ShouldNotBeNil)
			So(err, ShouldHaveGRPCStatus, codes.NotFound)
			So(res, ShouldBeNil)
		})

		Convey("invalid refhash", func() {
			req := &analysispb.GetTestVariantAnalysisRequest{
				Project:     "project",
				TestId:      "test_id_1",
				VariantHash: "variant_hash",
				RefHash:     "12345",
			}
			res, err := server.Get(ctx, req)
			So(err, ShouldNotBeNil)
			So(err, ShouldHaveGRPCStatus, codes.InvalidArgument)
			So(res, ShouldBeNil)
		})

		Convey("ok", func() {
			// Insert test variant branch to Spanner.
			tvb := &tvbr.TestVariantBranch{
				IsNew:       true,
				Project:     "project",
				TestID:      "test_id",
				VariantHash: "variant_hash",
				RefHash:     []byte("ref_hash"),
				SourceRef: &analysispb.SourceRef{
					System: &analysispb.SourceRef_Gitiles{
						Gitiles: &analysispb.GitilesRef{
							Host:    "host",
							Project: "proj",
							Ref:     "ref",
						},
					},
				},
				Variant: &analysispb.Variant{
					Def: map[string]string{
						"k": "v",
					},
				},
				InputBuffer: &inputbuffer.Buffer{
					HotBuffer: inputbuffer.History{
						Verdicts: []inputbuffer.PositionVerdict{
							{
								CommitPosition:   20,
								IsSimpleExpected: true,
								Hour:             time.Unix(3600, 0),
							},
						},
					},
					ColdBuffer: inputbuffer.History{
						Verdicts: []inputbuffer.PositionVerdict{
							{
								CommitPosition: 30,
								Hour:           time.Unix(7200, 0),
								Details: inputbuffer.VerdictDetails{
									IsExonerated: true,
									Runs: []inputbuffer.Run{
										{
											ExpectedResultCount:   3,
											UnexpectedResultCount: 4,
											IsDuplicate:           true,
										},
										{
											ExpectedResultCount:   2,
											UnexpectedResultCount: 1,
										},
									},
								},
							},
						},
					},
				},
				FinalizingSegment: &changepointspb.Segment{
					State:                        changepointspb.SegmentState_FINALIZING,
					HasStartChangepoint:          true,
					StartPosition:                100,
					StartHour:                    timestamppb.New(time.Unix(3600, 0)),
					StartPositionLowerBound_99Th: 95,
					StartPositionUpperBound_99Th: 105,
					FinalizedCounts: &changepointspb.Counts{
						UnexpectedResults: 1,
					},
				},
				FinalizedSegments: &changepointspb.Segments{
					Segments: []*changepointspb.Segment{
						{
							State:                        changepointspb.SegmentState_FINALIZED,
							StartPosition:                50,
							StartHour:                    timestamppb.New(time.Unix(3600, 0)),
							StartPositionLowerBound_99Th: 45,
							StartPositionUpperBound_99Th: 55,
							FinalizedCounts: &changepointspb.Counts{
								UnexpectedResults: 2,
							},
						},
					},
				},
			}
			mutation, err := tvb.ToMutation()
			So(err, ShouldBeNil)
			testutil.MustApply(ctx, mutation)

			hexStr := hex.EncodeToString(tvb.RefHash)
			req := &analysispb.GetTestVariantAnalysisRequest{
				Project:     "project",
				TestId:      "test_id",
				VariantHash: "variant_hash",
				RefHash:     hexStr,
			}
			res, err := server.Get(ctx, req)
			So(err, ShouldBeNil)
			diff := cmp.Diff(res, &analysispb.TestVariantAnalysis{
				Project:           "project",
				TestId:            "test_id",
				VariantHash:       "variant_hash",
				RefHash:           "7265665f68617368", // hex string of "ref_hash".
				Variant:           tvb.Variant,
				SourceRef:         tvb.SourceRef,
				FinalizingSegment: tvb.FinalizingSegment,
				FinalizedSegments: tvb.FinalizedSegments.Segments,
				HotBuffer: &analysispb.InputBuffer{
					Length: 1,
					Verdicts: []*analysispb.PositionVerdict{
						{
							CommitPosition: 20,
							Hour:           timestamppb.New(time.Unix(3600, 0)),
							Runs: []*analysispb.PositionVerdict_Run{
								{
									ExpectedResultCount: 1,
								},
							},
						},
					},
				},
				ColdBuffer: &analysispb.InputBuffer{
					Length: 1,
					Verdicts: []*analysispb.PositionVerdict{
						{
							CommitPosition: 30,
							Hour:           timestamppb.New(time.Unix(7200, 0)),
							IsExonerated:   true,
							Runs: []*analysispb.PositionVerdict_Run{
								{
									ExpectedResultCount:   3,
									UnexpectedResultCount: 4,
									IsDuplicate:           true,
								},
								{
									ExpectedResultCount:   2,
									UnexpectedResultCount: 1,
								},
							},
						},
					},
				},
			}, cmp.Comparer(proto.Equal))
			So(diff, ShouldEqual, "")
		})
	})
}
