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

package rdb

import (
	// "context"

	"github.com/golang/mock/gomock"

	"google.golang.org/protobuf/types/known/emptypb"

	"go.chromium.org/luci/common/proto"

	rdbpb "go.chromium.org/luci/resultdb/proto/v1"
)

type MockRecorderClient struct {
	Client *rdbpb.MockRecorderClient
}

func NewMockRecorderClient(ctl *gomock.Controller) *MockRecorderClient {
	mockClient := rdbpb.NewMockRecorderClient(ctl)
	return &MockRecorderClient{
		Client: mockClient,
	}
}

func (mc *MockRecorderClient) MarkInvocationSubmitted(req *rdbpb.MarkInvocationSubmittedRequest, err error) {
	mc.Client.EXPECT().MarkInvocationSubmitted(gomock.Any(), proto.MatcherEqual(req)).AnyTimes().Return(&emptypb.Empty{}, err)
}
