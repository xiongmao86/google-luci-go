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

// Package model contains datastore model definitions
package model

import (
	"context"
	"fmt"
	"time"

	"go.chromium.org/luci/gae/service/datastore"
)

// AuthDBSnapshot is a model of a CrIA datastore entity,
// contains deserialized ReplicationPushRequest for some revision.
type AuthDBSnapshot struct {
	Kind string `gae:"$kind,AuthDBSnapshot"`
	ID   int    `gae:"$id"`

	// Deflated serialized ReplicationPushRequest proto message
	AuthDBDeflated []byte `gae:"auth_db_deflated,noindex"`

	AuthDBDeflatedSHA512 string `gae:"auth_db_deflated_sha512"`

	// SHA256 hex digest of auth_db (before compression)
	AuthDBSha256 string `gae:"auth_db_sha256,noindex"`

	// When this revision was created
	CreatedTS time.Time `gae:"created_ts"`
}

// AuthDBSnapshotLatest points to the latest stored AuthDBSnapshot
// entity. Exists as a single instance with key ('AuthDBSnapshotLatest, 'latest')
type AuthDBSnapshotLatest struct {
	Kind string `gae:"$kind,AuthDBSnapshotLatest"`
	ID   string `gae:"$id,latest"`

	// Revision number of latest stored AuthDBSnaphost. Monotonically increases.
	AuthDBRev int `gae:"auth_db_rev,noindex"`

	// SHA256 hex digest of latest AuthDBSnapshot's auth_db (before compression).
	AuthDBSha256 string `gae:"auth_db_sha256,noindex"`

	AuthDBDeflatedSHA512 string `gae:"auth_db_deflated_sha512"`

	// When latest stored AuthDBSnaphost was created (and this entity updated).
	ModifiedTS time.Time `gae:"modified_ts,noindex"`
}

// GetAuthDBSnapshot retrieves AuthDBSnapshot at given revision
func GetAuthDBSnapshot(ctx context.Context, rev int) (*AuthDBSnapshot, error) {
	snap := &AuthDBSnapshot{
		ID: rev,
	}
	if err := datastore.Get(ctx, snap); err != nil && err != datastore.ErrNoSuchEntity {
		return nil, fmt.Errorf("error getting AuthDBSnapshot: %v", err)
	}
	return snap, nil
}

// GetLatestAuthDBSnapshot retrieves AuthDBSnapshotLatest from the datastore
func GetLatestAuthDBSnapshot(ctx context.Context) (*AuthDBSnapshotLatest, error) {
	latest := &AuthDBSnapshotLatest{}

	if err := datastore.Get(ctx, latest); err != nil && err != datastore.ErrNoSuchEntity {
		return nil, fmt.Errorf("error getting AuthDBSnapshotLatest: %v", err)
	}
	return latest, nil
}
