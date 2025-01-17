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
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/auth/authdb"

	"go.chromium.org/luci/auth_service/impl/model"
	"go.chromium.org/luci/auth_service/impl/util/cache"
)

// The lifetime of a cached AuthDB before it is considered stale.
const authDBCacheExpiration = 30 * time.Second

var tracer = otel.Tracer("go.chromium.org/luci/auth_service")

// AuthDBProvider knows how to produce an up-to-date authdb.DB instance.
//
// It caches it in memory, refetching it from Datastore when it detects the
// cached copy is stale.
type AuthDBProvider struct {
	cached cache.Capsule
}

// GetAuthDB returns an instance of authdb.DB to use for ACL checks.
//
// Fetches it from the datastore if necessary. May return a slightly stale
// copy if another goroutine is already fetching it.
func (a *AuthDBProvider) GetAuthDB(ctx context.Context) (db authdb.DB, err error) {
	ctx, span := tracer.Start(ctx, "go.chromium.org/luci/auth_service/impl/GetAuthDB")
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}()

	val, err := a.cached.Get(ctx, authDBFetcher(ctx))
	if err != nil {
		return nil, err
	}

	return val.(*authdb.SnapshotDB), nil
}

func authDBFetcher(ctx context.Context) func(prev any) (updated any, exp time.Duration, err error) {
	return func(prev any) (updated any, exp time.Duration, err error) {
		var fresh *authdb.SnapshotDB
		if prev == nil {
			fresh, err = fetch(ctx)
		} else {
			fresh, err = refresh(ctx, prev.(*authdb.SnapshotDB))
		}
		if err != nil {
			return nil, 0, err
		}
		return fresh, authDBCacheExpiration, nil
	}
}

func fetch(ctx context.Context) (*authdb.SnapshotDB, error) {
	// Transactionally fetch all data (including AuthReplicationState with the
	// freshest revision).
	logging.Debugf(ctx, "Fetching AuthDB from the datastore")
	snap, err := model.TakeSnapshot(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "failed to make AuthDB snapshot").Err()
	}
	snapDB, err := snap.ToAuthDB(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "failed to process AuthDB snapshot").Err()
	}

	logging.Debugf(ctx, "Fetched AuthDB rev %d", snapDB.Rev)
	return snapDB, nil
}

func refresh(ctx context.Context, prev *authdb.SnapshotDB) (*authdb.SnapshotDB, error) {
	// Grab the latest AuthDB revision number in the datastore.
	latestState, err := model.GetReplicationState(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "failed to check the latest AuthDB revision").Err()
	}

	if prev == nil || prev.Rev < latestState.AuthDBRev {
		return fetch(ctx)
	}

	// Cached DB is still fresh.
	logging.Debugf(ctx, "Cached AuthDB is still fresh at rev %d", prev.Rev)
	return prev, nil
}

// RefreshPeriodically runs a loop that periodically refreshes the cached copy
// of AuthDB.
func (a *AuthDBProvider) RefreshPeriodically(ctx context.Context) {
	for {
		if r := <-clock.After(ctx, 30*time.Second); r.Err != nil {
			return // the context is canceled
		}
		if _, err := a.GetAuthDB(ctx); err != nil {
			logging.Errorf(ctx, "Failed to refresh AuthDB: %s", err)
		}
	}
}
