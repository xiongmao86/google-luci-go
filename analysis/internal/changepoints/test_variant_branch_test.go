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
	"context"
	"testing"
	"time"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/analysis/internal/testutil"
	analysispb "go.chromium.org/luci/analysis/proto/v1"
	"go.chromium.org/luci/server/span"
)

func TestFetchUpdateTestVariantBranch(t *testing.T) {
	Convey("Fetch not found", t, func() {
		ctx := testutil.IntegrationTestContext(t)
		_, found, err := FetchTestVariantBranch(span.Single(ctx), "proj", "test_id", "variant_hash", "git_hash")
		So(err, ShouldBeNil)
		So(found, ShouldBeFalse)
	})

	Convey("Update and fetch", t, func() {
		ctx := testutil.IntegrationTestContext(t)
		tvb := &TestVariantBranch{
			IsNew:          true,
			Project:        "proj",
			TestID:         "test_id",
			VariantHash:    "variant_hash",
			GitVariantHash: "git_hash",
			Variant: &analysispb.Variant{
				Def: map[string]string{
					"key1": "val1",
					"key2": "val2",
				},
			},
			InputBuffer: &InputBuffer{
				HotBufferCapacity: 100,
				HotBuffer: History{
					Verdicts: []PositionVerdict{
						{
							CommitPosition:   15,
							IsSimpleExpected: true,
							Hour:             time.Unix(0, 0),
						},
					},
				},
				ColdBufferCapacity: 2000,
				ColdBuffer: History{
					Verdicts: []PositionVerdict{
						{
							CommitPosition:   13,
							IsSimpleExpected: true,
							Hour:             time.Unix(0, 0),
						},
					},
				},
				IsColdBufferDirty: true,
			},
			RecentChangepointCount: 1,
		}
		mutation := tvb.ToMutation()
		_, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
			span.BufferWrite(ctx, mutation)
			return nil
		})

		So(err, ShouldBeNil)

		res, found, err := FetchTestVariantBranch(span.Single(ctx), "proj", "test_id", "variant_hash", "git_hash")
		So(err, ShouldBeNil)
		So(found, ShouldBeTrue)

		// When we fetch, the record is not new any more.
		// Also, the cold buffer is not dirty.
		tvb.IsNew = false
		tvb.InputBuffer.IsColdBufferDirty = false
		So(res, ShouldResemble, tvb)
	})
}
