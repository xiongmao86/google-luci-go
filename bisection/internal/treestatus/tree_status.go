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

// Package treestatus contains logic for interacting with the LUCI Tree Status service.
package treestatus

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/lhttp"
	"go.chromium.org/luci/grpc/prpc"
	"go.chromium.org/luci/server/auth"
	tspb "go.chromium.org/luci/tree_status/proto/v1"
)

// TreeState represents the state of a tree.
type TreeState string

const (
	// Open indicates the tree is open.
	Open TreeState = "Open"
	// Closed indicates the tree is closed.
	Closed TreeState = "Closed"
)

// Status represents the status of a tree.
type Status struct {
	// The username of the user who created this status.
	CreateUser string
	// The message associated with this status.
	Message string
	// The general state (open/closed).
	TreeState TreeState
	// The time this status was created.
	CreateTime time.Time
	// The name of the builder that closed the tree (if applicable).
	ClosingBuilderName string
}

// Client is the client to communicate with the Tree Status service.
type Client struct {
	client tspb.TreeStatusClient
}

// mockedClientKey is the context key to indicate using mocked client in tests.
var mockedClientKey = "mock tree status client"

// NewClient creates a new client to communicate with the Tree Status service.
// The luciTreeStatusHost parameter should be the hostname of the Tree Status service
// (e.g., "luci-tree-status.appspot.com").
func NewClient(ctx context.Context, luciTreeStatusHost string) (*Client, error) {
	// Check for mock client in tests
	if mockClient, ok := ctx.Value(&mockedClientKey).(tspb.TreeStatusClient); ok {
		return &Client{client: mockClient}, nil
	}

	// Get RPC transport authenticated as the service itself
	transport, err := auth.GetRPCTransport(ctx, auth.AsSelf)
	if err != nil {
		return nil, errors.Fmt("getting RPC transport: %w", err)
	}

	rpcOpts := prpc.DefaultOptions()
	rpcOpts.Insecure = lhttp.IsLocalHost(luciTreeStatusHost)
	prpcClient := &prpc.Client{
		C:                     &http.Client{Transport: transport},
		Host:                  luciTreeStatusHost,
		Options:               rpcOpts,
		MaxConcurrentRequests: 100,
	}

	return &Client{
		client: tspb.NewTreeStatusPRPCClient(prpcClient),
	}, nil
}

// GetStatus gets the latest status for a tree.
func (c *Client) GetStatus(ctx context.Context, treeName string) (*Status, error) {
	request := &tspb.GetStatusRequest{
		Name: fmt.Sprintf("trees/%s/status/latest", treeName),
	}
	response, err := c.client.GetStatus(ctx, request)
	if err != nil {
		return nil, errors.Fmt("getting status for tree %s: %w", treeName, err)
	}

	generalState := Closed
	if response.GeneralState == tspb.GeneralState_OPEN {
		generalState = Open
	}

	return &Status{
		CreateUser:         response.CreateUser,
		Message:            response.Message,
		TreeState:          generalState,
		CreateTime:         response.CreateTime.AsTime(),
		ClosingBuilderName: response.ClosingBuilderName,
	}, nil
}

// CreateStatus creates a new status update for a tree.
func (c *Client) CreateStatus(ctx context.Context, treeName string, status *Status) error {
	generalState := tspb.GeneralState_OPEN
	if status.TreeState == Closed {
		generalState = tspb.GeneralState_CLOSED
	}

	// Only set closing builder name if the tree is being closed
	closingBuilderName := ""
	if status.TreeState == Closed {
		closingBuilderName = status.ClosingBuilderName
	}

	request := &tspb.CreateStatusRequest{
		Parent: fmt.Sprintf("trees/%s/status", treeName),
		Status: &tspb.Status{
			GeneralState:       generalState,
			Message:            status.Message,
			ClosingBuilderName: closingBuilderName,
		},
	}

	_, err := c.client.CreateStatus(ctx, request)
	if err != nil {
		return errors.Fmt("creating status for tree %s: %w", treeName, err)
	}

	return nil
}

// UseMockedClient returns a context with a mocked TreeStatusClient for testing.
// This allows tests to inject a mock client instead of making real RPC calls.
func UseMockedClient(ctx context.Context, mockClient tspb.TreeStatusClient) context.Context {
	return context.WithValue(ctx, &mockedClientKey, mockClient)
}
