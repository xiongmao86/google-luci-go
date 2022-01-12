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

package variantrecords

import (
	"context"
	"testing"
	"time"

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

func TestRecordVariants(t *testing.T) {
	Convey(`RecordVariants`, t, func() {
		ctx := testutil.SpannerTestContext(t)

		variant1 := createVariantForTest("1")
		variant2 := createVariantForTest("2")

		// Record variants from test results.
		commitTimestamp, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
			variants := []*pb.TestResult{
				createTestResultForTest("test-id-1", variant1),
				createTestResultForTest("test-id-1", variant2),
				createTestResultForTest("test-id-2", variant1),
			}

			RecordVariants(ctx, "chromium:public", variants)
			return nil
		})
		So(err, ShouldBeNil)

		// Check test-id-1 variants are recorded.
		var1, lastRecordTime, err := GetVariantRecord(span.Single(ctx), "chromium:public", "test-id-1", pbutil.VariantHash(variant1))
		So(err, ShouldBeNil)
		So(var1, ShouldResembleProto, variant1)
		So(*lastRecordTime, ShouldEqual, commitTimestamp)
		var2, lastRecordTime, err := GetVariantRecord(span.Single(ctx), "chromium:public", "test-id-1", pbutil.VariantHash(variant2))
		So(err, ShouldBeNil)
		So(var2, ShouldResembleProto, variant2)
		So(*lastRecordTime, ShouldEqual, commitTimestamp)

		// Check test-id-2 variants are recorded.
		var1, lastRecordTime, err = GetVariantRecord(span.Single(ctx), "chromium:public", "test-id-2", pbutil.VariantHash(variant1))
		So(err, ShouldBeNil)
		So(var1, ShouldResembleProto, variant1)
		So(*lastRecordTime, ShouldEqual, commitTimestamp)
		var2, lastRecordTime, err = GetVariantRecord(span.Single(ctx), "chromium:public", "test-id-2", pbutil.VariantHash(variant2))
		So(err, ShouldNotBeNil)
		So(var2, ShouldBeNil)
		So(lastRecordTime, ShouldBeNil)

		// Record more variants from test results after one second.
		time.Sleep(time.Second)
		updatedCommitTimestamp, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
			variants := []*pb.TestResult{
				{
					TestId:      "test-id-1",
					VariantHash: pbutil.VariantHash(variant1),
					Variant:     variant1,
				},
			}

			RecordVariants(ctx, "chromium:public", variants)
			return nil
		})
		So(err, ShouldBeNil)

		// variant1 from test-id-1 should have the updated lastRecordTime.
		var1, lastRecordTime, err = GetVariantRecord(span.Single(ctx), "chromium:public", "test-id-1", pbutil.VariantHash(variant1))
		So(err, ShouldBeNil)
		So(var1, ShouldResembleProto, variant1)
		So(*lastRecordTime, ShouldEqual, updatedCommitTimestamp)

		// Other variant records should be unchanged.
		var2, lastRecordTime, err = GetVariantRecord(span.Single(ctx), "chromium:public", "test-id-1", pbutil.VariantHash(variant2))
		So(err, ShouldBeNil)
		So(var2, ShouldResembleProto, variant2)
		So(*lastRecordTime, ShouldEqual, commitTimestamp)
		var1, lastRecordTime, err = GetVariantRecord(span.Single(ctx), "chromium:public", "test-id-2", pbutil.VariantHash(variant1))
		So(err, ShouldBeNil)
		So(var1, ShouldResembleProto, variant1)
		So(*lastRecordTime, ShouldEqual, commitTimestamp)
		var2, lastRecordTime, err = GetVariantRecord(span.Single(ctx), "chromium:public", "test-id-2", pbutil.VariantHash(variant2))
		So(err, ShouldNotBeNil)
		So(var2, ShouldBeNil)
		So(lastRecordTime, ShouldBeNil)
	})
}

func TestListVariants(t *testing.T) {
	Convey(`ListVariants`, t, func() {
		ctx := testutil.SpannerTestContext(t)

		variant1 := createVariantForTest("1")
		variant2 := createVariantForTest("2")
		variant3 := createVariantForTest("3")
		variant4 := createVariantForTest("4")

		// Record variants from test results.
		_, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
			variants := []*pb.TestResult{
				createTestResultForTest("test-id-1", variant1),
				createTestResultForTest("test-id-1", variant2),
				createTestResultForTest("test-id-1", variant3),
				createTestResultForTest("test-id-2", variant4),
			}

			RecordVariants(ctx, "chromium:public", variants)
			return nil
		})
		So(err, ShouldBeNil)

		Convey(`e2e`, func() {
			// Query the first page.
			req := &pb.ListVariantsRequest{
				Realm:    "chromium:public",
				TestId:   "test-id-1",
				PageSize: 2,
			}
			res, err := ListVariantRecord(span.Single(ctx), req)
			pageToken := res.GetNextPageToken()

			expected := &pb.ListVariantsResponse{
				Variants: []*pb.VariantBundle{
					{
						Variant: variant1,
						Hash:    pbutil.VariantHash(variant1),
					},
					{
						Variant: variant2,
						Hash:    pbutil.VariantHash(variant2),
					},
				},
				NextPageToken: pageToken,
			}

			So(err, ShouldBeNil)
			So(res, ShouldResembleProto, expected)
			So(pageToken, ShouldNotBeEmpty)

			// Query the second page.
			req = &pb.ListVariantsRequest{
				Realm:     "chromium:public",
				TestId:    "test-id-1",
				PageSize:  2,
				PageToken: pageToken,
			}
			res, err = ListVariantRecord(span.Single(ctx), req)

			expected = &pb.ListVariantsResponse{
				Variants: []*pb.VariantBundle{
					{
						Variant: variant3,
						Hash:    pbutil.VariantHash(variant3),
					},
				},
			}

			So(err, ShouldBeNil)
			So(res, ShouldResembleProto, expected)
		})

	})
}
