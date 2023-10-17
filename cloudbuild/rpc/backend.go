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
	"time"

	"github.com/golang/protobuf/proto"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/server/auth"

	bbpb "go.chromium.org/luci/buildbucket/proto"
)

// Backend implements pb.TaskBackendServer.
type TaskBackend struct {
}

// Ensure TaskBackend implements pb.TaskBackendServer.
var _ bbpb.TaskBackendServer = &TaskBackend{}

// timeKey is the key to a time.Time in the context.
var timeKey = "start time"

// withStartTime returns a new context with the given time.Time set.
func withStartTime(ctx context.Context, t time.Time) context.Context {
	return context.WithValue(ctx, &timeKey, t)
}

func commonPrelude(ctx context.Context, methodName string, req proto.Message) (context.Context, error) {
	logging.Debugf(ctx, "%q called %q with request %s", auth.CurrentIdentity(ctx), methodName, proto.MarshalTextString(req))
	return withStartTime(ctx, clock.Now(ctx)), nil
}

// commonPostlude converts an appstatus error to a gRPC error and logs it.
// Requires a *bqlog.Bundler in the context (see commonPrelude).
func commonPostlude(ctx context.Context, methodName string, rsp proto.Message, err error) error {
	return appstatus.GRPCifyAndLog(ctx, err)
}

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
