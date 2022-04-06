// Copyright 2022 The LUCI Authors.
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
	"sort"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/pagination"
	"go.chromium.org/luci/resultdb/internal/permissions"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/server/span"
)

// QueryReachableInvocations implements pb.ResultDBServer.
func (s *resultDBServer) QueryReachableInvocations(ctx context.Context, in *pb.QueryReachableInvocationsRequest) (*pb.QueryReachableInvocationsResponse, error) {
	if err := permissions.VerifyInvNames(ctx, permGetInvocation, in.Invocations...); err != nil {
		return nil, err
	}

	if err := validateQueryRequest(in); err != nil {
		return nil, appstatus.BadRequest(err)
	}

	firstInvName, err := parseQueryReachableInvocationsPageToken(in.PageToken)
	if err != nil {
		return nil, err
	}

	// Open a transaction.
	ctx, cancel := span.ReadOnlyTransaction(ctx)
	defer cancel()

	// Find all the reachable invocations
	invIDs, err := invocations.Reachable(ctx, invocations.MustParseNames(in.Invocations))
	if err != nil {
		return nil, errors.Annotate(err, "failed to read the reach").Err()
	}

	invNames := invIDs.Names()
	offset := sort.SearchStrings(invNames, firstInvName)
	if offset >= len(invNames) {
		return nil, pagination.InvalidToken(errors.Reason("no more invocations after %s", firstInvName).Err())
	}

	nextPageToken := ""
	nextOffset := offset + int(in.PageSize)
	if len(invNames) > nextOffset {
		nextPageToken = pagination.Token(invNames[nextOffset])
	} else {
		nextOffset = len(invNames)
	}

	return &pb.QueryReachableInvocationsResponse{
		Invocations:   invNames[offset:nextOffset],
		NextPageToken: nextPageToken,
	}, nil
}

func parseQueryReachableInvocationsPageToken(pageToken string) (firstInvName string, err error) {
	switch parts, err := pagination.ParseToken(pageToken); {
	case err != nil:
		return "", err
	case len(parts) == 0:
		return "", nil
	case len(parts) != 1:
		return "", pagination.InvalidToken(errors.Reason("expected 1 component, got %q", parts).Err())
	default:
		return parts[0], nil
	}
}
