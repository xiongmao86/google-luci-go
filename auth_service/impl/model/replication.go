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

// Package model contains datastore model definitions.
package model

import (
	"context"
	"time"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/datastore"
)

// AuthDBSnapshot is a model of a CrIA datastore entity,
// contains deserialized ReplicationPushRequest for some revision.
type AuthDBSnapshot struct {
	Kind string `gae:"$kind,AuthDBSnapshot"`
	ID   int    `gae:"$id"`

	// AuthDBDeflated is a serialized ReplicationPushRequest proto message.
	AuthDBDeflated []byte `gae:"auth_db_deflated,noindex"`

	// AuthDBSha256 is hex digest of auth_db (before compression).
	AuthDBSha256 string `gae:"auth_db_sha256,noindex"`

	// CreatedTS is when this revision was created.
	CreatedTS time.Time `gae:"created_ts"`

	_extra datastore.PropertyMap `gae:"-,extra"`
}

// GetAuthDBSnapshot retrieves AuthDBSnapshot at given revision.
//
// Returns datastore.ErrNoSuchEntity if Snapshot is missing.
// Returns luci-go annotated error if other error occurs.
func GetAuthDBSnapshot(ctx context.Context, rev int) (*AuthDBSnapshot, error) {
	snap := &AuthDBSnapshot{
		ID: rev,
	}
	if err := datastore.Get(ctx, snap); err != nil {
		if err == datastore.ErrNoSuchEntity {
			return nil, datastore.ErrNoSuchEntity
		} else {
			return nil, errors.Annotate(err, "error getting AuthDBSnapshot").Err()
		}
	}
	return snap, nil
}
