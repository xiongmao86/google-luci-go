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

	"go.chromium.org/luci/resultdb/internal/testutil"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/server/span"

	. "github.com/smartystreets/goconvey/convey"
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
		variant1 := createVariantForTest("1")
		variant2 := createVariantForTest("2")

		results := []*pb.TestResult{
			createTestResultForTest("test-id-1", variant1),
			createTestResultForTest("test-id-1", variant2),
			createTestResultForTest("test-id-2", variant1),
			createTestResultForTest("test-id-1", variant1),
		}

		utvs := FromTestResults("chromium:public", results)

		// Duplicate variants should be removed.
		So(utvs, ShouldHaveLength, 3)
		expectedUTV1 := &UniqueTestVariant{
			UniqueTestVariantID: UniqueTestVariantID{
				Realm:       "chromium:public",
				TestID:      "test-id-1",
				VariantHash: pbutil.VariantHash(variant1),
			},
			Variant:        variant1,
			LastRecordTime: time.Time{},
		}
		So(utvs[expectedUTV1.UniqueTestVariantID], ShouldResemble, expectedUTV1)

		expectedUTV2 := &UniqueTestVariant{
			UniqueTestVariantID: UniqueTestVariantID{
				Realm:       "chromium:public",
				TestID:      "test-id-1",
				VariantHash: pbutil.VariantHash(variant2),
			},
			Variant:        variant2,
			LastRecordTime: time.Time{},
		}
		So(utvs[expectedUTV2.UniqueTestVariantID], ShouldResemble, expectedUTV2)

		expectedUTV3 := &UniqueTestVariant{
			UniqueTestVariantID: UniqueTestVariantID{
				Realm:       "chromium:public",
				TestID:      "test-id-2",
				VariantHash: pbutil.VariantHash(variant1),
			},
			Variant:        variant1,
			LastRecordTime: time.Time{},
		}
		So(utvs[expectedUTV3.UniqueTestVariantID], ShouldResemble, expectedUTV3)
	})
}

func TestFilterIDsRecordedAfter(t *testing.T) {
	Convey(`FilterIDsRecordedAfter`, t, func() {
		ctx := testutil.SpannerTestContext(t)
		variant1 := createVariantForTest("1")
		variant2 := createVariantForTest("2")

		utv1 := &UniqueTestVariant{
			UniqueTestVariantID: UniqueTestVariantID{
				Realm:       "chromium:public",
				TestID:      "test-id-1",
				VariantHash: pbutil.VariantHash(variant1),
			},
			Variant:        variant1,
			LastRecordTime: time.Now().Add(-60 * time.Hour),
		}

		utv2 := &UniqueTestVariant{
			UniqueTestVariantID: UniqueTestVariantID{
				Realm:       "chromium:public",
				TestID:      "test-id-2",
				VariantHash: pbutil.VariantHash(variant1),
			},
			Variant:        variant1,
			LastRecordTime: time.Now().Add(-36 * time.Hour),
		}

		utv3 := &UniqueTestVariant{
			UniqueTestVariantID: UniqueTestVariantID{
				Realm:       "chromium:public",
				TestID:      "test-id-3",
				VariantHash: pbutil.VariantHash(variant1),
			},
			Variant:        variant1,
			LastRecordTime: time.Now().Add(-12 * time.Hour),
		}

		// Add an additional record with a different variant.
		utv4 := &UniqueTestVariant{
			UniqueTestVariantID: UniqueTestVariantID{
				Realm:       "chromium:public",
				TestID:      "test-id-1",
				VariantHash: pbutil.VariantHash(variant2),
			},
			Variant:        variant2,
			LastRecordTime: time.Now().Add(-12 * time.Hour),
		}

		// Add an additional record with a different realm.
		utv5 := &UniqueTestVariant{
			UniqueTestVariantID: UniqueTestVariantID{
				Realm:       "chromium:public-2",
				TestID:      "test-id-2",
				VariantHash: pbutil.VariantHash(variant1),
			},
			Variant:        variant1,
			LastRecordTime: time.Now().Add(-12 * time.Hour),
		}

		_, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
			InsertOrUpdate(ctx, utv1, utv2, utv3, utv4, utv5)
			return nil
		})
		So(err, ShouldBeNil)

		utvIDs := []UniqueTestVariantID{utv1.UniqueTestVariantID, utv2.UniqueTestVariantID, utv3.UniqueTestVariantID}

		utvIDsAfterFilter, err := FilterIDsRecordedAfter(span.Single(ctx), utvIDs, time.Now().Add(-24*time.Hour))
		So(err, ShouldBeNil)
		So(utvIDsAfterFilter, ShouldHaveLength, 1)
		So(utvIDsAfterFilter, ShouldContain, utv3.UniqueTestVariantID)

		utvIDsAfterFilter, err = FilterIDsRecordedAfter(span.Single(ctx), utvIDs, time.Now().Add(-48*time.Hour))
		So(err, ShouldBeNil)
		So(utvIDsAfterFilter, ShouldHaveLength, 2)
		So(utvIDsAfterFilter, ShouldContain, utv2.UniqueTestVariantID)
		So(utvIDsAfterFilter, ShouldContain, utv3.UniqueTestVariantID)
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
