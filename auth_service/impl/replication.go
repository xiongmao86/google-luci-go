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

package impl

import (
	"time"

	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/router"
)

type AuthDBSnapshot struct {
	// Mapping for datastore entity, contains deserialezed
	// ReplicationPushRequest for some revision
	Kind string `gae:"$kind"`
	ID   int    `gae:"$id"`

	// Deflated serialized ReplicationPushRequest proto message
	AuthDBDeflated []byte `gae:"auth_db_deflated"`

	AuthDBDeflatedSHA512 string `gae:"auth_db_deflated_sha512"`

	// SHA256 hex digest of auth_db (before compression)
	AuthDBSha256 string `gae:"auth_db_sha256"`

	// When this revision was created
	CreatedTS time.Time `gae:"created_ts"`
}

func Get_auth_db_snapshot(ctx *router.Context, rev int) (*AuthDBSnapshot, error) {
	// gets authdb snapshot at given revision
	snap := &AuthDBSnapshot{
		Kind: "AuthDBSnapshot",
		ID:   rev,
	}
	if err := datastore.Get(ctx.Context, snap); err != nil && err != datastore.ErrNoSuchEntity {
		return nil, err
	}
	return snap, nil
}
