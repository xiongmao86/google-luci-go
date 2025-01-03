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
	"context"
	"fmt"
	"testing"

	"github.com/golang/mock/gomock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/proto"
	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/gae/impl/memory"
	rdbpb "go.chromium.org/luci/resultdb/proto/v1"
)

func TestRecorderClient(t *testing.T) {
	t.Parallel()

	ctx := memory.Use(context.Background())
	ctl := gomock.NewController(t)
	defer ctl.Finish()
	mcf := NewMockRecorderClientFactory(ctl)

	ftt.Run("CreateInvocation", t, func(t *ftt.Test) {
		recorder, err := mcf.MakeClient(ctx, "rdbhost", "project")
		assert.NoErr(t, err)

		t.Run("OK", func(t *ftt.Test) {
			taskID := "65aba3a3e6b99310"
			realm := "project:bucket"
			deadline := testclock.TestRecentTimeLocal
			token := "token for 65aba3a3e6b99310"

			mcf.MockedClient.EXPECT().CreateInvocation(gomock.Any(),
				CreateInvReqMatcher{
					Expected: &rdbpb.CreateInvocationRequest{
						InvocationId: InvocationID(ctx, taskID),
						Invocation: &rdbpb.Invocation{
							ProducerResource: fmt.Sprintf("//app.appspot.com/tasks/%s", taskID),
							Realm:            realm,
							Deadline:         timestamppb.New(deadline),
						},
					},
				}, gomock.Any()).DoAndReturn(func(
				ctx context.Context,
				in *rdbpb.CreateInvocationRequest,
				opt grpc.CallOption) (*rdbpb.Invocation, error) {
				h, _ := opt.(grpc.HeaderCallOption)
				h.HeaderAddr.Set(rdbpb.UpdateTokenMetadataKey, token)
				return &rdbpb.Invocation{}, nil
			})

			token, err := recorder.CreateInvocation(ctx, taskID, realm, deadline)
			assert.NoErr(t, err)
			assert.That(t, token, should.Equal(token))
		})

		t.Run("no_update_token", func(t *ftt.Test) {
			taskID := "65aba3a3e6b99310"
			realm := "project:bucket"
			deadline := testclock.TestRecentTimeLocal
			mcf.MockedClient.EXPECT().CreateInvocation(gomock.Any(),
				CreateInvReqMatcher{
					Expected: &rdbpb.CreateInvocationRequest{
						InvocationId: InvocationID(ctx, taskID),
						Invocation: &rdbpb.Invocation{
							ProducerResource: fmt.Sprintf("//app.appspot.com/tasks/%s", taskID),
							Realm:            realm,
							Deadline:         timestamppb.New(deadline),
						},
					},
				}, gomock.Any()).Return(&rdbpb.Invocation{}, nil)

			_, err := recorder.CreateInvocation(ctx, taskID, realm, deadline)
			assert.That(t, err, should.ErrLike("missing update token"))
		})

		t.Run("fail", func(t *ftt.Test) {
			taskID := "65aba3a3e6b99310"
			realm := "project:bucket"
			deadline := testclock.TestRecentTimeLocal
			mcf.MockedClient.EXPECT().CreateInvocation(gomock.Any(),
				CreateInvReqMatcher{
					Expected: &rdbpb.CreateInvocationRequest{
						InvocationId: InvocationID(ctx, taskID),
						Invocation: &rdbpb.Invocation{
							ProducerResource: fmt.Sprintf("//app.appspot.com/tasks/%s", taskID),
							Realm:            realm,
							Deadline:         timestamppb.New(deadline),
						},
					},
				}, gomock.Any()).Return(nil, status.Errorf(codes.PermissionDenied, "boom"))

			_, err := recorder.CreateInvocation(ctx, taskID, realm, deadline)
			assert.That(t, err, should.ErrLike("boom"))
		})
	})

	ftt.Run("FinalizeInvocation", t, func(t *ftt.Test) {
		recorder, err := mcf.MakeClient(ctx, "rdbhost", "")
		assert.NoErr(t, err)

		t.Run("OK", func(t *ftt.Test) {
			taskID := "65aba3a3e6b99310"
			updateToken := "token for 65aba3a3e6b99310"
			expectedCtx := metadata.AppendToOutgoingContext(
				ctx, rdbpb.UpdateTokenMetadataKey, updateToken)
			mcf.MockedClient.EXPECT().FinalizeInvocation(expectedCtx,
				proto.MatcherEqual(&rdbpb.FinalizeInvocationRequest{
					Name: fmt.Sprintf("invocations/task-app.appspot.com-%s", taskID),
				}), gomock.Any()).Return(&rdbpb.Invocation{}, nil)

			err := recorder.FinalizeInvocation(ctx, taskID, updateToken)
			assert.NoErr(t, err)
		})

		t.Run("fail", func(t *ftt.Test) {
			taskID := "65aba3a3e6b99310"
			updateToken := "token for 65aba3a3e6b99310"
			mcf.MockedClient.EXPECT().FinalizeInvocation(gomock.Any(),
				proto.MatcherEqual(&rdbpb.FinalizeInvocationRequest{
					Name: fmt.Sprintf("invocations/task-app.appspot.com-%s", taskID),
				}), gomock.Any()).Return(nil, status.Errorf(codes.Internal, "internal"))

			err := recorder.FinalizeInvocation(ctx, taskID, updateToken)
			assert.That(t, err, should.ErrLike("internal"))
		})
	})
}
