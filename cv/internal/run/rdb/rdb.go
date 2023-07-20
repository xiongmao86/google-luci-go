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
	"context"
	"net/http"

	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/retry/transient"

	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/grpc/prpc"
	"go.chromium.org/luci/server/auth"

	rdbpb "go.chromium.org/luci/resultdb/proto/v1"
)

// mockRecorderClientKey is a context key indicating that a mocked resultdb is being used.
var mockRecorderClientKey = "used in tests only for setting the mock resultdb client"

type RecorderClient struct {
	client rdbpb.RecorderClient
}

// NewRecorderClient creates a new client to communicate with ResultDB, acting as LUCI CV
// to access data.
//
// Warning: Callers should be cautious to avoid "confuse deputy" issues when using this client.
// ResultDB does not check the accessed resource is in the project that it was intended in.
//
// A mock ResultDB Client is returned for testing when the the ResultDB client key is
// present in the context.
func NewRecorderClient(ctx context.Context, host string) (*RecorderClient, error) {
	// testing client
	mockClient, ok := ctx.Value(&mockRecorderClientKey).(*rdbpb.MockRecorderClient)
	if ok {
		return &RecorderClient{
			client: mockClient,
		}, nil
	}

	transport, err := auth.GetRPCTransport(ctx, auth.AsSelf)
	if err != nil {
		return nil, err
	}

	return &RecorderClient{
		client: rdbpb.NewRecorderPRPCClient(
			&prpc.Client{
				C:                &http.Client{Transport: transport},
				Host:             host,
				Options:          prpc.DefaultOptions(),
				MaxContentLength: 100 * 1000 * 1000, // 100 MiB.
			}),
	}, nil
}

func (rc *RecorderClient) MarkInvocationSubmitted(ctx context.Context, invocation string) error {
	req := &rdbpb.MarkInvocationSubmittedRequest{
		Invocation: invocation,
	}
	if _, err := rc.client.MarkInvocationSubmitted(ctx, req); err != nil {
		s, ok := appstatus.Get(err)
		if !ok {
			// no status code attached to the err
			return err
		}
		// Note: If it is already marked submitted the RPC will take no action, so
		// retrying these are safe.
		// PermissionDenied might indicate that either invocation cannot be found
		// or we do not have permission so we avoid retries.
		switch s.Code() {
		case codes.PermissionDenied, codes.InvalidArgument:
			return errors.Annotate(err, "failed to mark %s submitted", invocation).Err()
		default:
			return errors.Annotate(err, "failed to mark %s submitted", invocation).Tag(transient.Tag).Err()
		}
	}

	return nil
}
