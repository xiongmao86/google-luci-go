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

// Package model contains model definitions for Auth Service.
//
// This file contains functionality related to getting permissions
// from the latest Realms object.
package model

import (
	"context"

	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/auth/service/protocol"

	"go.chromium.org/luci/auth_service/api/rpcpb"
	"go.chromium.org/luci/auth_service/impl/util/zlib"
)

// processSnapshot is a helper function to get the
// ReplicationPushRequest from the given AuthDBSnapshot.
func processSnapshot(authDBSnapshot *AuthDBSnapshot) (*protocol.ReplicationPushRequest, error) {
	authDBBlob, err := zlib.Decompress(authDBSnapshot.AuthDBDeflated)
	if err != nil {
		return nil, errors.Annotate(err, "error decompressing AuthDBDeflated").Err()
	}

	req := &protocol.ReplicationPushRequest{}
	if err := proto.Unmarshal(authDBBlob, req); err != nil {
		return nil, errors.Annotate(err, "error unmarshalling AuthDB blob").Err()
	}

	return req, nil
}

func getRealms(ctx context.Context) (*protocol.Realms, error) {
	snapshotLatest, err := GetAuthDBSnapshotLatest(ctx)
	if err != nil {
		return nil, err
	}
	snapshot, err := GetAuthDBSnapshot(ctx, snapshotLatest.AuthDBRev, false)
	if err != nil {
		return nil, err
	}
	// Decompress and unmarshal snapshot.
	req, err := processSnapshot(snapshot)
	if err != nil {
		return nil, err
	}

	if req.AuthDb == nil {
		return nil, errors.New("Snapshot had no AuthDB")
	}

	return req.AuthDb.Realms, nil
}

func GetPrincipalPermissions(ctx context.Context, principalQuery string) (*rpcpb.PrincipalPermissions, error) {
	realms, err := getRealms(ctx)
	if err != nil {
		return nil, err
	}
	var realmPermissions []*rpcpb.RealmPermissions
	for _, realm := range realms.Realms {
		permIndex := []uint32{}
		bindings := realm.Bindings
		for _, binding := range bindings {
			principals := binding.Principals
			for _, principal := range principals {
				if principal == principalQuery {
					permIndex = append(permIndex, binding.Permissions...)
					break
				}
			}
		}
		permissionNames := []string{}
		if len(permIndex) == 0 {
			continue
		}
		permissions := realms.Permissions
		for _, index := range permIndex {
			permissionNames = append(permissionNames, permissions[index].Name)
		}
		realmPermissions = append(realmPermissions, &rpcpb.RealmPermissions{
			Name:        realm.Name,
			Permissions: permissionNames,
		})
	}

	// If no principal found in any realms, return invalid argument error.
	if len(realmPermissions) == 0 {
		return nil, errors.Annotate(ErrInvalidArgument, "unknown principal: %s", principalQuery).Err()
	}

	return &rpcpb.PrincipalPermissions{
		RealmPermissions: realmPermissions,
	}, nil
}
