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

package resultdb

import (
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
	"go.chromium.org/luci/resultdb/internal/pagination"
	"go.chromium.org/luci/resultdb/internal/testmetadata"
	"go.chromium.org/luci/resultdb/internal/testutil"
	"go.chromium.org/luci/resultdb/internal/testutil/insert"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/resultdb/rdbperms"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"
	"google.golang.org/grpc/codes"
)

func TestQueryTestMetadata(t *testing.T) {
	Convey(`QueryTestMetadata`, t, func() {
		ctx := auth.WithState(testutil.SpannerTestContext(t), &authtest.FakeState{
			Identity: "user:someone@example.com",
			IdentityPermissions: []authtest.RealmPermission{
				{Realm: "testproject:testrealm1", Permission: rdbperms.PermListTestMetadata},
				{Realm: "testproject:testrealm2", Permission: rdbperms.PermListTestMetadata},
			},
		})
		rows := []*testmetadata.TestMetadataRow{
			insert.MakeTestMetaDataRow("testproject", "test1", "testrealm1", []byte("hash1")),      // Expected in to return.
			insert.MakeTestMetaDataRow("testproject", "test1", "testrealm2", []byte("hash1")),      // Duplicated row with allowed realm.
			insert.MakeTestMetaDataRow("testproject", "test1", "testrealm2", []byte("hash2")),      // Expected in to return.
			insert.MakeTestMetaDataRow("testproject", "test2", "testrealm1", []byte("hash1")),      // Different test.
			insert.MakeTestMetaDataRow("testprojectother", "test1", "testrealm1", []byte("hash1")), // Different project.
			insert.MakeTestMetaDataRow("testprojectother", "test1", "testrealm3", []byte("hash3")), // Realm with no permission.
		}
		testutil.MustApply(ctx, insert.TestMetadataRows(rows)...)

		srv := newTestResultDBService()

		Convey(`Permission denied`, func() {
			res, err := srv.QueryTestMetadata(ctx, &pb.QueryTestMetadataRequest{Project: "x"})
			So(err, ShouldHaveAppStatus, codes.PermissionDenied)
			So(res, ShouldBeNil)
		})

		Convey(`invalid request `, func() {
			Convey("no predicate", func() {
				res, err := srv.QueryTestMetadata(ctx, &pb.QueryTestMetadataRequest{Project: "testproject"})
				So(err, ShouldHaveAppStatus, codes.InvalidArgument)
				So(err, ShouldErrLike, "predicate")
				So(res, ShouldBeNil)
			})

			Convey("invalid page size", func() {
				res, err := srv.QueryTestMetadata(ctx, &pb.QueryTestMetadataRequest{
					Project: "testproject",
					Predicate: &pb.TestMetadataPredicate{
						TestIds: []string{"test"},
					},
					PageSize: -1,
				})
				So(err, ShouldHaveAppStatus, codes.InvalidArgument)
				So(err, ShouldErrLike, "page_size")
				So(res, ShouldBeNil)
			})
		})

		Convey(`valid request`, func() {
			res, err := srv.QueryTestMetadata(ctx, &pb.QueryTestMetadataRequest{
				Project: "testproject",
				Predicate: &pb.TestMetadataPredicate{
					TestIds: []string{"test1"},
				},
				PageSize:  0,
				PageToken: "",
			})
			So(err, ShouldBeNil)
			So(res.TestMetadata, ShouldResembleProto, []*pb.TestMetadata{
				rows[0].TestMetadata,
				rows[2].TestMetadata,
			})
		})

		Convey(`Try next page`, func() {
			res, err := srv.QueryTestMetadata(ctx, &pb.QueryTestMetadataRequest{
				Project: "testproject",
				Predicate: &pb.TestMetadataPredicate{
					TestIds: []string{"test1"},
				},
				PageSize:  3,
				PageToken: pagination.Token("test1", "hash1", "testrealm1"),
			})
			So(err, ShouldBeNil)
			So(res.TestMetadata, ShouldResembleProto, []*pb.TestMetadata{
				rows[2].TestMetadata,
			})
		})
	})
}
