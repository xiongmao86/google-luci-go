// Copyright 2024 The LUCI Authors.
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
	"go.chromium.org/luci/resultdb/rdbperms"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestValidateGetInstructionRequest(t *testing.T) {
	t.Parallel()
	Convey("ValidateGetInstructionRequest", t, func() {
		Convey("Invalid name", func() {
			req := &pb.GetInstructionRequest{}
			_, err := validateGetInstructionRequest(req)
			So(err, ShouldErrLike, "unspecified")
		})
		Convey("Step instruction name", func() {
			req := &pb.GetInstructionRequest{
				Name: "builds/12345/steps/step/1",
			}
			parsed, err := validateGetInstructionRequest(req)
			So(err, ShouldBeNil)
			So(parsed, ShouldResemble, &ParsedInstructionName{
				StepInstructionName: &ParsedStepInstructionName{
					BuildID:  12345,
					StepName: "step",
					Index:    1,
				},
			})
		})
		Convey("Test instruction name", func() {
			req := &pb.GetInstructionRequest{
				Name: "builds/12345/invocations/inv/tests/test/results/result",
			}
			parsed, err := validateGetInstructionRequest(req)
			So(err, ShouldBeNil)
			So(parsed, ShouldResemble, &ParsedInstructionName{
				TestInstructionName: &ParsedTestInstructionName{
					BuildID:      12345,
					InvocationID: "inv",
					TestID:       "test",
					ResultID:     "result",
				},
			})
		})
	})
}

func TestGetInstruction(t *testing.T) {
	Convey(`GetInstruction`, t, func() {
		ctx := auth.WithState(testutil.SpannerTestContext(t), &authtest.FakeState{
			Identity: "user:someone@example.com",
			IdentityPermissions: []authtest.RealmPermission{
				{Realm: "testproject:testrealm", Permission: rdbperms.PermGetInstruction},
			},
		})
		srv := newTestResultDBService()

		Convey(`Permission denied`, func() {
			testutil.MustApply(ctx,
				insert.Invocation("build-12345", pb.Invocation_ACTIVE, map[string]any{"Realm": "secretproject:testrealm"}),
			)
			req := &pb.GetInstructionRequest{Name: "builds/12345/steps/step/1"}
			_, err := srv.GetInstruction(ctx, req)
			So(err, ShouldHaveAppStatus, codes.PermissionDenied)
		})

		Convey(`Exists`, func() {
			// Insert a Artifact.
			testutil.MustApply(ctx,
				insert.Invocation("build-12345", pb.Invocation_ACTIVE, map[string]any{"Realm": "testproject:testrealm"}),
			)
			req := &pb.GetInstructionRequest{Name: "builds/12345/steps/step/1"}
			_, err := srv.GetInstruction(ctx, req)
			So(err, ShouldBeNil)
		})
	})
}
