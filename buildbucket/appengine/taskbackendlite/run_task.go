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

package main

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/common/logging"

	pb "go.chromium.org/luci/buildbucket/proto"
)

// TaskBackendLite implements pb.TaskBackendLiteServer.
type TaskBackendLite struct {
}

// Ensure TaskBackendLite implements pb.TaskBackendLiteServer.
var _ pb.TaskBackendLiteServer = &TaskBackendLite{}

// NewBuilds returns a new pb.BuildsServer.
func NewTaskBackendLite() pb.TaskBackendLiteServer {
	return &TaskBackendLite{}
}

// RunTask handles the request to create a task.
func (*TaskBackendLite) RunTask(ctx context.Context, req *pb.RunTaskRequest) (*pb.RunTaskResponse, error) {
	logging.Warningf(ctx, "received a RunTask calling")
	return nil, status.Errorf(codes.Unimplemented, "RunTask in TaskBackendLite server has not been implemented")
}
