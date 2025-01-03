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

	"github.com/golang/mock/gomock"

	"go.chromium.org/luci/common/proto"
	rdbpb "go.chromium.org/luci/resultdb/proto/v1"
)

type mockClientFactory struct {
	MockedClient *rdbpb.MockRecorderClient
}

// MakeClient implements RecorderClientFactory.
func (mcf *mockClientFactory) MakeClient(ctx context.Context, host string, project string) (*RecorderClient, error) {
	return &RecorderClient{
		client: mcf.MockedClient,
	}, nil
}

// NewMockRecorderClientFactory returns RecorderClientFactory to create
// mocked recorder client for tests.
func NewMockRecorderClientFactory(ctl *gomock.Controller) *mockClientFactory {
	return &mockClientFactory{MockedClient: rdbpb.NewMockRecorderClient(ctl)}
}

type CreateInvReqMatcher struct {
	Expected *rdbpb.CreateInvocationRequest
}

func (m CreateInvReqMatcher) Matches(x any) bool {
	req, ok := x.(*rdbpb.CreateInvocationRequest)
	if !ok {
		return false
	}
	if req.InvocationId != m.Expected.InvocationId {
		return false
	}
	// Ignore req.RequestID since it's a uuid.
	return proto.MatcherEqual(m.Expected.Invocation).Matches(req.Invocation)
}

func (m CreateInvReqMatcher) String() string {
	return "matches all fields of CreateInvocationRequest except RequestID"
}
