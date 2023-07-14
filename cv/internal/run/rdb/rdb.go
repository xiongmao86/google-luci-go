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
	"fmt"
	"net/http"
	"strconv"

	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/retry/transient"

	cvbqpb "go.chromium.org/luci/cv/api/bigquery/v1"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/bq"

	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/grpc/prpc"
	"go.chromium.org/luci/server/auth"

	"go.chromium.org/luci/resultdb/pbutil"
	rdbpb "go.chromium.org/luci/resultdb/proto/v1"
)

type Client struct {
	client rdbpb.RecorderClient
}

// mockRecorderClientKey is a context key indicating that a mocked resultdb is being used.
var mockRecorderClientKey = "used in tests only for setting the mock resultdb client"

// NewClient creates a new client to communicate with ResultDB, acting as LUCI CV
// to access data.
//
// Warning: Callers should be cautious to avoid "confuse deputy" issues when using this client.
// ResultDB does not check the accessed resource is in the project that it was intended in.
//
// A mock ResultDB Client is returned for testing when the the ResultDB client key is
// present in the context.
func NewClient(ctx context.Context, host string) (*Client, error) {
	// see rdb/testutil.go. If in test setting and mock client is in the context,
	// return that.
	if mockClient, ok := ctx.Value(&mockRecorderClientKey).(*rdbpb.MockRecorderClient); ok {
		return &Client{
			client: mockClient,
		}, nil
	}

	transport, err := auth.GetRPCTransport(ctx, auth.AsSelf)
	if err != nil {
		return nil, err
	}

	return &Client{
		client: rdbpb.NewRecorderPRPCClient(
			&prpc.Client{
				C:                &http.Client{Transport: transport},
				Host:             host,
				Options:          prpc.DefaultOptions(),
				MaxContentLength: 100 * 1000 * 1000, // 100 MiB.
			}),
	}, nil
}

// MarkInvocationSubmitted calls ResultDB to mark the invocation submitted.
func (nc *Client) MarkInvocationSubmitted(ctx context.Context, invocation string) error {
	req := &rdbpb.MarkInvocationSubmittedRequest{
		Invocation: invocation,
	}
	if _, err := nc.client.MarkInvocationSubmitted(ctx, req); err != nil {
		s, ok := appstatus.Get(err)
		if !ok {
			// no status code attached to the err
			panic("no status code")
			return err
		}
		// Note: If it is already marked submitted the RPC will take no action.
		switch s.Code() {
		// PermissionDenied might indicate that either invocation cannot be found
		// or we do not have permission.
		case codes.PermissionDenied, codes.InvalidArgument:
			return errors.Annotate(err, "failed to mark %s submitted", invocation).Err()
		default:
			// retry.
			return errors.Annotate(err, "failed to mark %s submitted", invocation).Tag(transient.Tag).Err()
		}
	}
	return nil
}

// ToInvcation translates a buildID into ResultDB invocation ID format.
func FullInvocationName(buildID string) (string, error) {
	inv := pbutil.InvocationName(fmt.Sprintf("build-%s", buildID))
	if err := pbutil.ValidateInvocationName(inv); err != nil {
		return "", errors.Annotate(err, "invalid invocation generated: %s", inv).Err()
	}
	return inv, nil
}

// findBuilds utilizes the same logic as BQ Export to determine builds associated
// with the submitted run ID.
func FindBuilds(ctx context.Context, run *run.Run) ([]*cvbqpb.Build, error) {
	builds, err := bq.ComputeAttemptBuilds(ctx, run)
	if err != nil {
		return nil, err
	}

	return builds, nil
}

// MarkRunSubmitted marks all builds under the given run submitted through ResultDB.
func MarkRunSubmitted(ctx context.Context, rdbc *Client, id common.RunID) error {
	r := &run.Run{ID: id}
	// Verify that the run exists.
	switch err := datastore.Get(ctx, r); {
	case err == datastore.ErrNoSuchEntity:
		return errors.Reason("Run not found").Err()
	case err != nil:
		return errors.Annotate(err, "failed to fetch Run").Tag(transient.Tag).Err()
	}

	builds, err := FindBuilds(ctx, r)
	if err != nil {
		return errors.Annotate(err, "failed to find builds").Err()
	}

	// By the time this task is to be enqueued, OnSubmissionCompleted should've
	// already verified that the builds have been merged, so no additional verification
	// is done here.
	for _, b := range builds {
		inv, err := FullInvocationName(strconv.Itoa(int(b.Id)))
		if err != nil {
			// This should never happen, unless invocation regex is modified.
			return err
		}
		if err = rdbc.MarkInvocationSubmitted(ctx, inv); err != nil {
			return err
		}
	}
	return nil
}
