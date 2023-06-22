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

// Package backend contains logic to communicate with Buildbucket TaskBackend.
package backend

import (
	"context"
	"net/http"

	"github.com/golang/mock/gomock"
	"google.golang.org/grpc"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/grpc/prpc"
	"go.chromium.org/luci/server/auth"

	"go.chromium.org/luci/buildbucket/appengine/internal/config"
	pb "go.chromium.org/luci/buildbucket/proto"
)

type TaskBackendClient interface {
	RunTask(ctx context.Context, taskReq *pb.RunTaskRequest, opts ...grpc.CallOption) (*pb.RunTaskResponse, error)
}

// Mocking TaskBackendClient.
type MockTaskBackendClientKey struct{}

type MockedClient struct {
	Client *MockTaskBackendClient
	Ctx    context.Context
}

// MockTaskBackendClient is a mock of TaskBackendClient interface.
type MockTaskBackendClient struct {
	ctrl     *gomock.Controller
	recorder *MockTaskBackendClientMockRecorder
}

// MockTaskBackendClientMockRecorder is the mock recorder for MockTaskBackendClient.
type MockTaskBackendClientMockRecorder struct {
	mock *MockTaskBackendClient
}

// NewMockTaskBackendClient creates a new mock instance.
func NewMockTaskBackendClient(ctrl *gomock.Controller) *MockTaskBackendClient {
	mock := &MockTaskBackendClient{ctrl: ctrl}
	mock.recorder = &MockTaskBackendClientMockRecorder{mock}
	return mock
}

// RunTask Mocks the RunTask RPC.
func (mc *MockedClient) RunTask(ctx context.Context, taskReq *pb.RunTaskRequest, opts ...grpc.CallOption) (*pb.RunTaskResponse, error) {
	if taskReq.Target == "fail_me" {
		return nil, errors.Reason("idk, wanted to fail i guess :/").Err()
	}
	return &pb.RunTaskResponse{
		Task: &pb.Task{
			Id:       &pb.TaskID{Id: "abc123", Target: taskReq.Target},
			Link:     "this_is_a_url_link",
			UpdateId: 1,
		},
	}, nil
}

// NewMockedClient creates a MockedClient for testing.
func NewMockedClient(ctx context.Context, ctl *gomock.Controller) *MockedClient {
	mockClient := NewMockTaskBackendClient(ctl)
	return &MockedClient{
		Client: mockClient,
		Ctx:    context.WithValue(ctx, MockTaskBackendClientKey{}, mockClient),
	}
}

// CreateRawPrpcClient creates a raw prps client.
func CreateRawPrpcClient(ctx context.Context, host, project string) (client *prpc.Client, err error) {
	t, err := auth.GetRPCTransport(ctx, auth.AsProject, auth.WithProject(project))
	if err != nil {
		return nil, err
	}
	client = &prpc.Client{
		C:       &http.Client{Transport: t},
		Host:    host,
		Options: prpc.DefaultOptions(),
	}
	return
}

// Implementing TaskBackendClient.

// Client is the client to communicate with TaskBackend.
// It wraps a pb.TaskBackendClient.
type Client struct {
	client TaskBackendClient
}

// NewClient creates a client for buildbucket to communicate with a backend.
func NewClient(ctx context.Context, bld *pb.Build, infra *pb.BuildInfra) (*Client, error) {
	hostnname, err := computeHostnameFromTarget(ctx, infra.Backend.Task.Id.Target)
	if err != nil {
		return nil, err
	}
	client, err := newRawTaskBackendClient(ctx, hostnname, bld.Builder.Project)
	if err != nil {
		return nil, err
	}
	return &Client{
		client: client,
	}, nil
}

func computeHostnameFromTarget(ctx context.Context, target string) (hostname string, err error) {
	globalCfg, err := config.GetSettingsCfg(ctx)
	if err != nil {
		return "", errors.Annotate(err, "could not get global settings config").Err()
	}
	for _, config := range globalCfg.Backends {
		if config.Target == target {
			return config.Hostname, nil
		}
	}
	return "", errors.Reason("could not find target in global config settings").Err()
}

func newRawTaskBackendClient(ctx context.Context, host string, project string) (TaskBackendClient, error) {
	if mockClient, ok := ctx.Value(MockTaskBackendClientKey{}).(TaskBackendClient); ok {
		return mockClient, nil
	}
	prpcClient, err := CreateRawPrpcClient(ctx, host, project)
	if err != nil {
		return nil, err
	}
	return pb.NewTaskBackendPRPCClient(prpcClient), nil
}

// RunTask returns for the requested task.
func (c *Client) RunTask(ctx context.Context, taskReq *pb.RunTaskRequest, opts ...grpc.CallOption) (*pb.RunTaskResponse, error) {
	return c.client.RunTask(ctx, taskReq)
}
