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

package rpc

import (
	"context"

	bbpb "go.chromium.org/luci/buildbucket/proto"
)

// TaskBackend implements pb.TaskBackendServer.
type TaskBackend struct {
}

// Ensure TaskBackend implements pb.TaskBackendServer.
var _ bbpb.TaskBackendServer = &TaskBackend{}

func (*TaskBackend) CancelTasks(context.Context, *bbpb.CancelTasksRequest) (*bbpb.CancelTasksResponse, error) {
	return nil, nil
}

func (*TaskBackend) FetchTasks(context.Context, *bbpb.FetchTasksRequest) (*bbpb.FetchTasksResponse, error) {
	return nil, nil
}

func (*TaskBackend) ValidateConfigs(context.Context, *bbpb.ValidateConfigsRequest) (*bbpb.ValidateConfigsResponse, error) {
	return nil, nil
}

func (*TaskBackend) RunTask(context.Context, *bbpb.RunTaskRequest) (*bbpb.RunTaskResponse, error) {
	return nil, nil
}
