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

package uniquetestvariants

import (
	"context"
	"testing"
	"time"

	"cloud.google.com/go/spanner"
	"go.chromium.org/luci/resultdb/internal/testutil"
	"go.chromium.org/luci/resultdb/pbutil"
	"go.chromium.org/luci/server/span"

	pb "go.chromium.org/luci/resultdb/proto/v1"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func createVariantForTest(id string) *pb.Variant {
	return &pb.Variant{
		Def: map[string]string{
			"key1": "val" + id,
			"key2": "val" + id,
		},
	}
}

func createTestResultForTest(testID string, variant *pb.Variant) *pb.TestResult {
	return &pb.TestResult{
		TestId:      testID,
		VariantHash: pbutil.VariantHash(variant),
		Variant:     variant,
	}
}

func TestFromTestResults(t *testing.T) {
	Convey(`FromTestResults`, t, func() {
		ctx := testutil.SpannerTestContext(t)

		variant1 := createVariantForTest("1")
		variant2 := createVariantForTest("2")

		results := []*pb.TestResult{
			createTestResultForTest("test-id-1", variant1),
			createTestResultForTest("test-id-1", variant2),
			createTestResultForTest("test-id-2", variant1),
			createTestResultForTest("test-id-1", variant1),
		}

		uniqueVariants, err := QueryFromTestResults(span.Single(ctx), "chromium:public", results)
		So(err, ShouldBeNil)

		// Duplicate variants should be removed.
		So(uniqueVariants, ShouldHaveLength, 3)
		expectedUV1 := &UniqueTestVariant{
			UniqueTestVariantID: UniqueTestVariantID{
				Realm:       "chromium:public",
				TestID:      "test-id-1",
				VariantHash: pbutil.VariantHash(variant1),
			},
			Variant:        variant1,
			LastRecordTime: spanner.CommitTimestamp,
		}
		So(uniqueVariants, ShouldContain, expectedUV1)

		expectedUV2 := &UniqueTestVariant{
			UniqueTestVariantID: UniqueTestVariantID{
				Realm:       "chromium:public",
				TestID:      "test-id-1",
				VariantHash: pbutil.VariantHash(variant2),
			},
			Variant:        variant2,
			LastRecordTime: spanner.CommitTimestamp,
		}
		So(uniqueVariants, ShouldContain, expectedUV2)

		expectedUV3 := &UniqueTestVariant{
			UniqueTestVariantID: UniqueTestVariantID{
				Realm:       "chromium:public",
				TestID:      "test-id-2",
				VariantHash: pbutil.VariantHash(variant1),
			},
			Variant:        variant1,
			LastRecordTime: spanner.CommitTimestamp,
		}
		So(uniqueVariants, ShouldContain, expectedUV3)
	})
}

func TestFilterRecordedBefore(t *testing.T) {
	Convey(`FilterRecordedBefore`, t, func() {
		variant := createVariantForTest("1")

		utv1 := &UniqueTestVariant{
			UniqueTestVariantID: UniqueTestVariantID{
				Realm:       "chromium:public",
				TestID:      "test-id-1",
				VariantHash: pbutil.VariantHash(variant),
			},
			Variant:        variant,
			LastRecordTime: time.Now().Add(-60 * time.Hour),
		}

		utv2 := &UniqueTestVariant{
			UniqueTestVariantID: UniqueTestVariantID{
				Realm:       "chromium:public",
				TestID:      "test-id-2",
				VariantHash: pbutil.VariantHash(variant),
			},
			Variant:        variant,
			LastRecordTime: time.Now().Add(-36 * time.Hour),
		}

		utv3 := &UniqueTestVariant{
			UniqueTestVariantID: UniqueTestVariantID{
				Realm:       "chromium:public",
				TestID:      "test-id-3",
				VariantHash: pbutil.VariantHash(variant),
			},
			Variant:        variant,
			LastRecordTime: time.Now().Add(-12 * time.Hour),
		}

		uniqueVariants := FilterRecordedBefore([]*UniqueTestVariant{utv1, utv2, utv3}, time.Now().Add(-24*time.Hour))
		So(uniqueVariants, ShouldResemble, []*UniqueTestVariant{utv1, utv2})

		uniqueVariants = FilterRecordedBefore([]*UniqueTestVariant{utv1, utv2, utv3}, time.Now().Add(-48*time.Hour))
		So(uniqueVariants, ShouldResemble, []*UniqueTestVariant{utv1})
	})
}

func TestInsertOrUpdate(t *testing.T) {
	Convey(`InsertOrUpdate`, t, func() {
		ctx := testutil.SpannerTestContext(t)

		variant1 := createVariantForTest("1")
		variant2 := createVariantForTest("2")

		id1 := UniqueTestVariantID{Realm: "chromium:public", TestID: "test-id-1", VariantHash: pbutil.VariantHash(variant1)}
		id2 := UniqueTestVariantID{Realm: "chromium:public", TestID: "test-id-1", VariantHash: pbutil.VariantHash(variant2)}
		id3 := UniqueTestVariantID{Realm: "chromium:public", TestID: "test-id-2", VariantHash: pbutil.VariantHash(variant1)}
		id4 := UniqueTestVariantID{Realm: "chromium:public", TestID: "test-id-2", VariantHash: pbutil.VariantHash(variant2)}
		id5 := UniqueTestVariantID{Realm: "chromium:public", TestID: "test-id-3", VariantHash: pbutil.VariantHash(variant1)}

		// Record variants from test results.
		commitTimestamp, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
			results := []*pb.TestResult{
				createTestResultForTest("test-id-1", variant1),
				createTestResultForTest("test-id-1", variant2),
				createTestResultForTest("test-id-2", variant1),
			}
			uniqueVariants, err := QueryFromTestResults(ctx, "chromium:public", results)
			So(err, ShouldBeNil)

			InsertOrUpdate(ctx, uniqueVariants...)
			return nil
		})
		So(err, ShouldBeNil)

		// Check if unique variant 1 is recorded.
		var1, err := Read(span.Single(ctx), id1)
		So(err, ShouldBeNil)
		So(var1.Variant, ShouldResembleProto, variant1)
		So(var1.LastRecordTime, ShouldEqual, commitTimestamp)

		// Check if unique variant 2 is recorded.
		var2, err := Read(span.Single(ctx), id2)
		So(err, ShouldBeNil)
		So(var2.Variant, ShouldResembleProto, variant2)
		So(var2.LastRecordTime, ShouldEqual, commitTimestamp)

		// Check if unique variant 3 is recorded.
		var3, err := Read(span.Single(ctx), id3)
		So(err, ShouldBeNil)
		So(var3.Variant, ShouldResembleProto, variant1)
		So(var3.LastRecordTime, ShouldEqual, commitTimestamp)

		// Unique variant 4 should not exist.
		var4, err := Read(span.Single(ctx), id4)
		So(err, ShouldNotBeNil)
		So(var4, ShouldBeNil)

		// Record more variants from test results after one second.
		time.Sleep(time.Second)
		updatedCommitTimestamp, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
			results := []*pb.TestResult{
				createTestResultForTest("test-id-1", variant1),
				createTestResultForTest("test-id-2", variant2),
			}
			uniqueVariants, err := QueryFromTestResults(ctx, "chromium:public", results)
			So(err, ShouldBeNil)

			InsertOrUpdate(ctx, uniqueVariants...)
			return nil
		})
		So(err, ShouldBeNil)

		// Unique variant 1 should have the updated lastRecordTime.
		var1, err = Read(span.Single(ctx), id1)
		So(err, ShouldBeNil)
		So(var1.Variant, ShouldResembleProto, variant1)
		So(var1.LastRecordTime, ShouldNotEqual, commitTimestamp)
		So(var1.LastRecordTime, ShouldEqual, updatedCommitTimestamp)

		// Unique variant 2 should be unchanged.
		var2, err = Read(span.Single(ctx), id2)
		So(err, ShouldBeNil)
		So(var2.Variant, ShouldResembleProto, variant2)
		So(var2.LastRecordTime, ShouldEqual, commitTimestamp)

		// Unique variant 3 should be unchanged.
		var3, err = Read(span.Single(ctx), id3)
		So(err, ShouldBeNil)
		So(var3.Variant, ShouldResembleProto, variant1)
		So(var3.LastRecordTime, ShouldEqual, commitTimestamp)

		// Unique variant 4 should be recorded.
		var4, err = Read(span.Single(ctx), id4)
		So(err, ShouldBeNil)
		So(var4.Variant, ShouldResembleProto, variant2)
		So(var4.LastRecordTime, ShouldEqual, updatedCommitTimestamp)

		// Query unique test variants after they are updated.
		results := []*pb.TestResult{
			createTestResultForTest("test-id-1", variant1),
			createTestResultForTest("test-id-2", variant1),
			createTestResultForTest("test-id-3", variant1),
		}
		uniqueVariants, err := QueryFromTestResults(span.Single(ctx), "chromium:public", results)
		So(err, ShouldBeNil)
		So(uniqueVariants, ShouldHaveLength, 3)

		uniqueVariantsMap := make(map[UniqueTestVariantID]*UniqueTestVariant, len(uniqueVariants))
		for _, uv := range uniqueVariants {
			id := UniqueTestVariantID{
				Realm:       uv.Realm,
				TestID:      uv.TestID,
				VariantHash: uv.VariantHash,
			}
			uniqueVariantsMap[id] = uv
		}

		// Unique variant 1 should have the updated lastRecordTime.
		So(uniqueVariantsMap[id1].LastRecordTime, ShouldEqual, updatedCommitTimestamp)

		// Unique variant 3 should have the original lastRecordTime.
		So(uniqueVariantsMap[id3].LastRecordTime, ShouldEqual, commitTimestamp)

		// Unique variant 5 should have the lastRecordTime set to time.Time{}.
		So(uniqueVariantsMap[id5].LastRecordTime, ShouldEqual, time.Time{})
	})
}

func TestQuery(t *testing.T) {
	Convey(`Query`, t, func() {
		ctx := testutil.SpannerTestContext(t)

		variant1 := createVariantForTest("1")
		variant2 := createVariantForTest("2")
		variant3 := createVariantForTest("3")
		variant4 := createVariantForTest("4")

		// Record variants from test results.
		_, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
			results := []*pb.TestResult{
				createTestResultForTest("test-id-1", variant1),
				createTestResultForTest("test-id-1", variant2),
				createTestResultForTest("test-id-1", variant3),
				createTestResultForTest("test-id-2", variant4),
			}
			uniqueVariants, err := QueryFromTestResults(ctx, "chromium:public", results)
			So(err, ShouldBeNil)

			InsertOrUpdate(ctx, uniqueVariants...)
			return nil
		})
		So(err, ShouldBeNil)

		Convey(`E2E`, func() {
			// Query the first page.
			req := &pb.QueryUniqueTestVariantsRequest{
				Realm:    "chromium:public",
				TestId:   "test-id-1",
				PageSize: 2,
			}
			res, err := Query(span.Single(ctx), req)
			pageToken := res.GetNextPageToken()

			expected := &pb.QueryUniqueTestVariantsResponse{
				Variants: []*pb.UniqueTestVariant{
					{
						Realm:       "chromium:public",
						TestId:      "test-id-1",
						VariantHash: pbutil.VariantHash(variant1),
						Variant:     variant1,
					},
					{
						Realm:       "chromium:public",
						TestId:      "test-id-1",
						VariantHash: pbutil.VariantHash(variant2),
						Variant:     variant2,
					},
				},
				NextPageToken: pageToken,
			}

			So(err, ShouldBeNil)
			So(res, ShouldResembleProto, expected)
			So(pageToken, ShouldNotBeEmpty)

			// Query the second page.
			req = &pb.QueryUniqueTestVariantsRequest{
				Realm:     "chromium:public",
				TestId:    "test-id-1",
				PageSize:  2,
				PageToken: pageToken,
			}
			res, err = Query(span.Single(ctx), req)

			expected = &pb.QueryUniqueTestVariantsResponse{
				Variants: []*pb.UniqueTestVariant{
					{
						Realm:       "chromium:public",
						TestId:      "test-id-1",
						VariantHash: pbutil.VariantHash(variant3),
						Variant:     variant3,
					},
				},
			}

			So(err, ShouldBeNil)
			So(res, ShouldResembleProto, expected)
		})

	})
}
