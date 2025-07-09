// Copyright 2025 The LUCI Authors.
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

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/grpc/grpcutil/testing/grpccode"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"

	"go.chromium.org/luci/resultdb/internal/testutil"
	"go.chromium.org/luci/resultdb/internal/testutil/insert"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/resultdb/rdbperms"
)

func TestGetRootInvocation(t *testing.T) {
	ftt.Run("GetRootInvocation", t, func(t *ftt.Test) {
		const realm = "testproject:testrealm"

		now := testclock.TestRecentTimeUTC
		ctx := testutil.SpannerTestContext(t)
		ctx, _ = testclock.UseTime(ctx, now)

		// Insert a root invocation.
		testData := insert.MakeRootInvocation("root-inv-id", pb.RootInvocation_FINALIZED)
		testData.Realm = realm
		testutil.MustApply(ctx, t, insert.RootInvocation(testData)...)

		// Setup authorisation.
		authState := &authtest.FakeState{
			Identity: "user:someone@example.com",
			IdentityPermissions: []authtest.RealmPermission{
				{Realm: realm, Permission: rdbperms.PermGetRootInvocation},
			},
		}
		ctx = auth.WithState(ctx, authState)

		req := &pb.GetRootInvocationRequest{
			Name: "rootInvocations/root-inv-id",
		}

		srv := newTestResultDBService()

		t.Run("valid", func(t *ftt.Test) {
			rsp, err := srv.GetRootInvocation(ctx, req)
			assert.Loosely(t, err, should.BeNil)
			assert.Loosely(t, rsp.Name, should.Equal("rootInvocations/root-inv-id"))
			assert.Loosely(t, rsp.RootInvocationId, should.Equal("root-inv-id"))
			assert.Loosely(t, rsp.State, should.Equal(pb.RootInvocation_FINALIZED))
			assert.Loosely(t, rsp.Realm, should.Equal(realm))
			assert.Loosely(t, rsp.CreateTime.AsTime(), should.Match(testData.CreateTime))
			assert.Loosely(t, rsp.Creator, should.Equal(testData.CreatedBy))
			assert.Loosely(t, rsp.FinalizeStartTime.AsTime(), should.Match(testData.FinalizeStartTime.Time))
			assert.Loosely(t, rsp.FinalizeTime.AsTime(), should.Match(testData.FinalizeTime.Time))
			assert.Loosely(t, rsp.ProducerResource, should.Equal(testData.ProducerResource))
			assert.Loosely(t, rsp.Sources, should.Match(testData.Sources))
			assert.Loosely(t, rsp.SourcesFinal, should.BeTrue)
			assert.Loosely(t, rsp.Tags, should.Match(testData.Tags))
			assert.Loosely(t, rsp.Properties, should.Match(testData.Properties))
			assert.Loosely(t, rsp.BaselineId, should.Equal("baseline"))
		})

		t.Run("does not exist", func(t *ftt.Test) {
			req.Name = "rootInvocations/non-existent"
			_, err := srv.GetRootInvocation(ctx, req)
			assert.Loosely(t, err, grpccode.ShouldBe(codes.NotFound))
			assert.Loosely(t, err, should.ErrLike("rootInvocations/non-existent not found"))
		})

		t.Run("permission denied", func(t *ftt.Test) {
			authState.IdentityPermissions = removePermission(authState.IdentityPermissions, rdbperms.PermGetRootInvocation)

			_, err := srv.GetRootInvocation(ctx, req)
			assert.Loosely(t, err, grpccode.ShouldBe(codes.PermissionDenied))
			assert.Loosely(t, err, should.ErrLike("caller does not have permission resultdb.rootInvocations.get"))
		})

		t.Run("invalid request", func(t *ftt.Test) {
			t.Run("name", func(t *ftt.Test) {
				t.Run("invalid", func(t *ftt.Test) {
					req.Name = "invalid-name"
					_, err := srv.GetRootInvocation(ctx, req)
					assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
					assert.Loosely(t, err, should.ErrLike("name: does not match"))
				})
				t.Run("empty", func(t *ftt.Test) {
					req.Name = ""
					_, err := srv.GetRootInvocation(ctx, req)
					assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
					assert.Loosely(t, err, should.ErrLike("name: unspecified"))
				})
			})
		})
	})
}
