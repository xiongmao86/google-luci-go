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

package pagination

import (
	"context"
	"testing"

	"github.com/google/tink/go/aead"
	"github.com/google/tink/go/keyset"
	"google.golang.org/grpc/codes"

	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/server/secrets"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestPagination(t *testing.T) {
	t.Parallel()

	Convey("Encode/Decode works", t, func() {
		ctx := context.Background()
		const (
			defaultPageSize = 10
			maxPageSize     = 100
			kind1           = "kind-1"
			kind2           = "kind-2"
			inToken1        = "secret may be here"
		)
		kh, err := keyset.NewHandle(aead.AES256GCMKeyTemplate())
		So(err, ShouldBeNil)
		aead, err := aead.New(kh)
		So(err, ShouldBeNil)
		ctx = secrets.SetPrimaryTinkAEADForTest(ctx, aead)

		Convey("OK", func() {
			Convey("non-empty page token without page size", func() {
				resp := buildbucketpb.ListBuildersResponse{}
				So(EncodeString(ctx, kind1, &resp, inToken1), ShouldBeNil)
				req := buildbucketpb.ListBuildersRequest{PageToken: resp.GetNextPageToken()}
				outToken, pageSize, err := DecodeString(ctx, kind1, &req, defaultPageSize, maxPageSize)
				So(err, ShouldBeNil)
				So(outToken, ShouldResemble, inToken1)
				So(pageSize, ShouldEqual, defaultPageSize)
			})
			Convey("empty page token, no page size", func() {
				resp := buildbucketpb.ListBuildersResponse{}
				So(EncodeString(ctx, kind1, &resp, ""), ShouldBeNil)
				req := buildbucketpb.ListBuildersRequest{PageToken: resp.GetNextPageToken()}
				outToken, pageSize, err := DecodeString(ctx, kind1, &req, defaultPageSize, maxPageSize)
				So(err, ShouldBeNil)
				So(outToken, ShouldResemble, "")
				So(pageSize, ShouldEqual, defaultPageSize)
			})
			Convey("capped page size", func() {
				req := buildbucketpb.ListBuildersRequest{PageSize: maxPageSize * 2}
				outToken, pageSize, err := DecodeString(ctx, kind1, &req, defaultPageSize, maxPageSize)
				So(err, ShouldBeNil)
				So(outToken, ShouldResemble, "")
				So(pageSize, ShouldEqual, maxPageSize)
			})
			Convey("allowable page size", func() {
				req := buildbucketpb.ListBuildersRequest{PageSize: 2}
				outToken, pageSize, err := DecodeString(ctx, kind1, &req, defaultPageSize, maxPageSize)
				So(err, ShouldBeNil)
				So(outToken, ShouldResemble, "")
				So(pageSize, ShouldEqual, 2)
			})
		})

		Convey("Request validation errors", func() {
			resp := buildbucketpb.ListBuildersResponse{}
			So(EncodeString(ctx, kind1, &resp, inToken1), ShouldBeNil)
			goodToken := resp.GetNextPageToken()
			req := buildbucketpb.ListBuildersRequest{PageToken: goodToken}

			Convey("bad base64", func() {
				tokenBytes := []byte(goodToken)
				tokenBytes[5] = '\\'
				req.PageToken = string(tokenBytes)
				_, _, err := DecodeString(ctx, kind1, &req, defaultPageSize, maxPageSize)
				So(err, ShouldErrLike, "illegal base64")
				So(err, ShouldHaveAppStatus, codes.InvalidArgument, "invalid page_token")
			})

			Convey("corrupted ciphertext", func() {
				req.PageToken = goodToken + "aaa"
				_, _, err := DecodeString(ctx, kind1, &req, defaultPageSize, maxPageSize)
				So(err, ShouldErrLike, "aead")
				So(err, ShouldHaveAppStatus, codes.InvalidArgument, "invalid page_token")
			})

			Convey("mismatching kind", func() {
				req.PageToken = goodToken
				_, _, err := DecodeString(ctx, kind2, &req, defaultPageSize, maxPageSize)
				So(err, ShouldErrLike, "aead")
				So(err, ShouldHaveAppStatus, codes.InvalidArgument, "invalid page_token")
			})

			Convey("negative page size", func() {
				req.PageSize = -1
				_, _, err := DecodeString(ctx, kind1, &req, defaultPageSize, maxPageSize)
				So(err, ShouldHaveAppStatus, codes.InvalidArgument, "invalid page_size")
			})
		})

		Convey("Invalid use errors", func() {
			Convey("server/secrets not configured", func() {
				ctx = context.Background()
				resp := buildbucketpb.ListBuildersResponse{}
				err := EncodeString(ctx, kind1, &resp, inToken1)
				So(err, ShouldNotBeNil)
			})

			Convey("bad default and max page", func() {
				req := buildbucketpb.ListBuildersRequest{}
				So(func() {
					_, _, _ = DecodeString(ctx, kind1, &req, 10, 5)
				}, ShouldPanicLike, "invalid use")
			})
		})
	})
}
