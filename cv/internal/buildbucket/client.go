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

package buildbucket

import (
	"context"
	"net/http"

	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/grpc/prpc"
	"go.chromium.org/luci/server/auth"
	"google.golang.org/grpc"
)

// Client defines a subset of Buildbucket API used by CV.
//
// For full definition, see:
// https://pkg.go.dev/go.chromium.org/luci/buildbucket/proto#BuildsClient
type Client interface {
	// GetBuild gets a build.
	GetBuild(ctx context.Context, in *buildbucketpb.GetBuildRequest, opts ...grpc.CallOption) (*buildbucketpb.Build, error)
	// SearchBuilds searches for builds.
	SearchBuilds(ctx context.Context, in *buildbucketpb.SearchBuildsRequest, opts ...grpc.CallOption) (*buildbucketpb.SearchBuildsResponse, error)

	// ScheduleBuild schedules a new build.
	ScheduleBuild(ctx context.Context, in *buildbucketpb.ScheduleBuildRequest, opts ...grpc.CallOption) (*buildbucketpb.Build, error)
	// CancelBuild cancels a build.
	CancelBuild(ctx context.Context, in *buildbucketpb.CancelBuildRequest, opts ...grpc.CallOption) (*buildbucketpb.Build, error)
}

// Factory creates Client tied to Gerrit host and LUCI project.
//
// Gerrit host and LUCI project determine the authentication being used.
type ClientFactory interface {
	MakeClient(ctx context.Context, host, luciProject string) (Client, error)
}

// NewClientFactory returns Factory for use in production.
func NewFactory() ClientFactory {
	return prodFactory{}
}

type prodFactory struct{}

func (prodFactory) MakeClient(ctx context.Context, host, luciProject string) (Client, error) {
	rt, err := auth.GetRPCTransport(ctx, auth.AsProject, auth.WithProject(luciProject))
	if err != nil {
		return nil, err
	}
	return buildbucketpb.NewBuildsPRPCClient(&prpc.Client{
		C:    &http.Client{Transport: rt},
		Host: host,
	}), nil
}
