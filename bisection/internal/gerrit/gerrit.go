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

// Package gerrit contains logic for interacting with Gerrit
package gerrit

import (
	"context"
	"fmt"
	"net/http"

	"go.chromium.org/luci/common/api/gerrit"
	"go.chromium.org/luci/common/logging"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
	"go.chromium.org/luci/server/auth"
)

// mockedGerritClientKey is the context key to indicate using mocked
// Gerrit client in tests
var mockedGerritClientKey = "mock Gerrit client"

func NewClient(ctx context.Context, host string) (gerritpb.GerritClient, error) {
	// TODO (aredulla): check if Gerrit actions are enabled in config settings

	if mockClient, ok := ctx.Value(&mockedGerritClientKey).(*gerritpb.MockGerritClient); ok {
		// return a mock Gerrit client for tests
		return mockClient, nil
	}

	t, err := auth.GetRPCTransport(ctx, auth.AsSelf, auth.WithScopes(gerrit.OAuthScope))
	if err != nil {
		return nil, err
	}

	return gerrit.NewRESTClient(&http.Client{Transport: t}, host, true)
}

func GetChange(ctx context.Context, gerritHost string, id string) (*gerritpb.ChangeInfo, error) {
	client, err := NewClient(ctx, gerritHost)
	if err != nil {
		logging.Errorf(ctx, "Cannot create Gerrit client")
		return nil, err
	}

	req := &gerritpb.ListChangesRequest{
		Query: fmt.Sprintf("commit:\"%s\"", id),
		Options: []gerritpb.QueryOption{
			gerritpb.QueryOption_LABELS,
			gerritpb.QueryOption_MESSAGES,
			gerritpb.QueryOption_CHANGE_ACTIONS,
			gerritpb.QueryOption_SKIP_MERGEABLE,
			gerritpb.QueryOption_CHECK,
		},
	}

	res, err := client.ListChanges(ctx, req)
	if err != nil {
		logging.Errorf(ctx, "Error getting review from Gerrit host %s for commit %s",
			gerritHost, id,
		)
		return nil, err
	}

	if len(res.Changes) == 0 {
		return nil, fmt.Errorf("No review from Gerrit host %s for commit %s",
			gerritHost, id,
		)
	}

	if len(res.Changes) > 1 {
		return nil, fmt.Errorf("Multiple reviews found from Gerrit host %s for commit %s",
			gerritHost, id,
		)
	}

	return res.Changes[0], nil
}
