// Copyright 2021 The LUCI Authors.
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

package example

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/tink/go/aead"
	"github.com/google/tink/go/keyset"

	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/logging/gologger"
	examplespb "go.chromium.org/luci/common/proto/examples"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	_ "go.chromium.org/luci/gae/service/datastore/crbug1242998safeget"
	"go.chromium.org/luci/server/secrets"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestListEntities(t *testing.T) {
	t.Parallel()

	Convey("ListEntities works", t, func() {
		ctx := memory.Use(context.Background())
		datastore.GetTestable(ctx).Consistent(true)
		if testing.Verbose() {
			ctx = logging.SetLevel(gologger.StdConfig.Use(ctx), logging.Debug)
		}

		// Throughout this test, only the entities(records) with even IDs are
		// readable.
		So((&Entity{ID: 1}).canRead(ctx), ShouldBeFalse)
		So((&Entity{ID: 5}).canRead(ctx), ShouldBeFalse)
		So((&Entity{ID: 2}).canRead(ctx), ShouldBeTrue)
		So((&Entity{ID: 8}).canRead(ctx), ShouldBeTrue)

		putRecord := func(i int) {
			err := datastore.Put(ctx, &Entity{ID: i, Value: fmt.Sprintf("%d", i)})
			if err != nil {
				panic(err)
			}
		}
		putRecords := func(from, to int) {
			for i := from; i < to; i++ {
				putRecord(i)
			}
		}

		kh, err := keyset.NewHandle(aead.AES256GCMKeyTemplate())
		So(err, ShouldBeNil)
		aead, err := aead.New(kh)
		So(err, ShouldBeNil)
		ctx = secrets.SetPrimaryTinkAEADForTest(ctx, aead)

		Convey("Empty", func() {
			resp, err := ListEntities(ctx, &examplespb.ListRequest{})
			So(err, ShouldBeNil)
			So(resp, ShouldResembleProto, &examplespb.ListResponse{})
		})

		Convey("Single page with default page size", func() {
			putRecords(1, defaultPageSize-1)
			resp, err := ListEntities(ctx, &examplespb.ListRequest{})
			So(err, ShouldBeNil)
			So(resp.GetNextPageToken(), ShouldResemble, "")
			So(len(resp.GetRecords()), ShouldBeLessThan, defaultPageSize)
		})

		Convey("Single page with several entries", func() {
			putRecords(1, 4)
			resp, err := ListEntities(ctx, &examplespb.ListRequest{PageSize: 3})
			So(err, ShouldBeNil)
			So(resp.GetNextPageToken(), ShouldResemble, "")
			So(resp.GetRecords(), ShouldResemble, []string{"2"})
		})

		Convey("Several pages", func() {
			putRecords(1, 11)
			resp1, err := ListEntities(ctx, &examplespb.ListRequest{PageSize: 3})
			So(err, ShouldBeNil)
			So(resp1.GetRecords(), ShouldResemble, []string{"2", "4", "6"})
			So(resp1.GetNextPageToken(), ShouldNotBeEmpty)

			Convey("with the very last page being empty", func() {
				resp2, err := ListEntities(ctx, &examplespb.ListRequest{PageSize: 2, PageToken: resp1.GetNextPageToken()})
				So(err, ShouldBeNil)
				So(resp2.GetRecords(), ShouldResemble, []string{"8", "10"})
				So(resp2.GetNextPageToken(), ShouldNotBeEmpty)

				resp3, err := ListEntities(ctx, &examplespb.ListRequest{PageSize: 2, PageToken: resp2.GetNextPageToken()})
				So(err, ShouldBeNil)
				So(resp3.GetRecords(), ShouldBeEmpty)
				So(resp3.GetNextPageToken(), ShouldBeEmpty)
			})

			Convey("with the last page non-empty", func() {
				resp2, err := ListEntities(ctx, &examplespb.ListRequest{PageSize: 5, PageToken: resp1.GetNextPageToken()})
				So(err, ShouldBeNil)
				So(resp2.GetRecords(), ShouldResemble, []string{"8", "10"})
				So(resp2.GetNextPageToken(), ShouldBeEmpty)
			})
		})
	})
}
