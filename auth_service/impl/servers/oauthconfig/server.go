// Copyright 2021 The LUCI Authors.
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

// Package oauthconfig contains OAuthConfig server implementation.
package oauthconfig

import (
	"context"

	"go.chromium.org/luci/auth_service/api/rpcpb"
	"go.chromium.org/luci/auth_service/impl/model"
	"go.chromium.org/luci/gae/service/datastore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Server implements Internals server.
type Server struct {
	rpcpb.UnimplementedOAuthServer
}

// GetOAuthConfig implements the corresponding RPC method.
func (*Server) GetOAuthConfig(ctx context.Context, _ *emptypb.Empty) (*rpcpb.OAuthConfig, error) {
	switch config, err := model.GetAuthGlobalConfig(ctx); {
	case err == nil:
		return config.ToProto(), nil
	case err == datastore.ErrNoSuchEntity:
		return nil, status.Error(codes.NotFound, "OAuth config not found")
	default:
		return nil, status.Errorf(codes.Internal, "failed to fetch OAuthConfig: %s", err)
	}
}
