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

package resultdb

import (
	"testing"

	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"

	"go.chromium.org/luci/resultdb/internal/testutil"
	"go.chromium.org/luci/resultdb/internal/testutil/insert"
	pb "go.chromium.org/luci/resultdb/proto/v1"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestQueryReachableInvocations(t *testing.T) {
	Convey(`QueryReachableInvocations`, t, func() {
		ctx := auth.WithState(testutil.SpannerTestContext(t), &authtest.FakeState{
			Identity: "user:someone@example.com",
			IdentityPermissions: []authtest.RealmPermission{
				{Realm: "testproject:testrealm", Permission: permGetInvocation},
			},
		})
		srv := newTestResultDBService()

		Convey(`Valid`, func() {
			// Insert some Invocations.
			testutil.MustApply(ctx,
				insert.Invocation("inv0", pb.Invocation_ACTIVE, map[string]interface{}{
					"Realm": "testproject:testrealm",
				}),
				insert.Invocation("inv1", pb.Invocation_ACTIVE, map[string]interface{}{
					"Realm": "testproject:testrealm",
				}),
				insert.Invocation("inv2", pb.Invocation_FINALIZED, nil),
				insert.Invocation("inv3", pb.Invocation_FINALIZED, nil),
				insert.Invocation("inv4", pb.Invocation_FINALIZED, nil),
				insert.Invocation("inv5", pb.Invocation_FINALIZED, nil),
				insert.Inclusion("inv0", "inv2"),
				insert.Inclusion("inv0", "inv3"),
				insert.Inclusion("inv1", "inv4"),
				insert.Inclusion("inv1", "inv5"),
			)

			// Fetch the first page.
			req := &pb.QueryReachableInvocationsRequest{
				Invocations: []string{"invocations/inv0", "invocations/inv1"},
				PageSize:    5,
			}
			res, err := srv.QueryReachableInvocations(ctx, req)
			So(err, ShouldBeNil)
			So(res.NextPageToken, ShouldNotBeEmpty)
			So(res.Invocations, ShouldResemble, []string{
				"invocations/inv0",
				"invocations/inv1",
				"invocations/inv2",
				"invocations/inv3",
				"invocations/inv4",
			})

			// Fetch the second page.
			req.PageToken = res.NextPageToken
			res, err = srv.QueryReachableInvocations(ctx, req)
			So(err, ShouldBeNil)
			So(res.NextPageToken, ShouldBeEmpty)
			So(res.Invocations, ShouldResemble, []string{
				"invocations/inv5",
			})
		})

		Convey(`Permission denied`, func() {
			testutil.MustApply(ctx,
				insert.Invocation("inv", pb.Invocation_ACTIVE, map[string]interface{}{
					"Realm": "testproject:testrealm",
				}),
				insert.Invocation("secretinv", pb.Invocation_ACTIVE, map[string]interface{}{
					"Realm": "secretproject:testrealm",
				}),
			)
			req := &pb.QueryReachableInvocationsRequest{
				Invocations: []string{"invocations/inv", "invocations/secretinv"},
			}
			res, err := srv.QueryReachableInvocations(ctx, req)
			So(err, ShouldHaveAppStatus, codes.PermissionDenied)
			So(res, ShouldBeNil)
		})
	})
}
