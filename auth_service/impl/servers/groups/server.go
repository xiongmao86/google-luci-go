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
//
// Package groups contains Groups server implementation.
package groups

import (
	"context"

	"go.chromium.org/luci/auth_service/api/rpcpb"
	"go.chromium.org/luci/auth_service/impl/model"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Server implements Groups server.
type Server struct {
	rpcpb.UnimplementedGroupsServer
}

// GetGroups implements the corresponding RPC method.
func (*Server) GetGroups(ctx context.Context, _ *emptypb.Empty) (*rpcpb.AuthGroups, error) {
	dsGroups, _ := model.GetAllAuthGroups(ctx)
	var authGroupList = []*rpcpb.AuthGroup{}
	// Build the list of AuthGroups to return.
	for _, group := range dsGroups {
		authGroupList = append(authGroupList, &rpcpb.AuthGroup{
			Name:             string(group.ID),
			Members:          getStringSlice(group.Members),
			Globs:            getStringSlice(group.Globs),
			NestedGroupNames: group.Nested,
			Description:      string(group.Description),
			Owners:           string(group.Owners),
			CreatedTs:        &timestamppb.Timestamp{Seconds: int64(group.CreatedTS.Second()), Nanos: int32(group.CreatedTS.Nanosecond())},
			CreatedBy:        string(group.CreatedBy),
		})
	}

	return &rpcpb.AuthGroups{
		Groups: authGroupList,
	}, nil
}

// getStringSlice converts a slice of slices of bytes to
// a slice of string.
func getStringSlice(items [][]byte) []string {
	var resultSlice = []string{}
	for _, item := range items {
		resultSlice = append(resultSlice, string(item))
	}
	return resultSlice
}
