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

package authdb

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"golang.org/x/sync/errgroup"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/data/caching/breadbox"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/auth_service/api/rpcpb"
	"go.chromium.org/luci/auth_service/impl/model"
)

// The maximum amount of time since a groups snapshot was taken before it is
// considered too stale and should be refreshed.
const maxStaleness = 30 * time.Second

var tracer = otel.Tracer("go.chromium.org/luci/auth_service")

type PermissionsSnapshot struct {
	authDBRev      int64
	permissionsMap map[string][]*rpcpb.RealmPermissions
}

type CachingPermissionsProvider struct {
	cached breadbox.Breadbox
}

// GetAllRealmPermissions gets realm and analyzes the principal permissions mapping.
// The result may be stale.
func (cgp *CachingPermissionsProvider) GetAllRealmPermissions(ctx context.Context) (map[string][]*rpcpb.RealmPermissions, error) {
	var val any
	var err error
	val, err = cgp.cached.Get(ctx, maxStaleness, permissionsRefresher)

	if err != nil {
		return nil, err
	}

	return val.(*PermissionsSnapshot).permissionsMap, nil
}

func permissionsRefresher(ctx context.Context, prev any) (updated any, err error) {
	var fresh *PermissionsSnapshot
	if prev == nil {
		fresh, err = fetch(ctx)
	} else {
		fresh, err = refetch(ctx, prev.(*PermissionsSnapshot))
	}
	if err != nil {
		return nil, err
	}
	return fresh, nil
}

// refetch fetches all AuthGroups only if outdated; otherwise, returns `prev`.
func refetch(ctx context.Context, prev *PermissionsSnapshot) (*PermissionsSnapshot, error) {
	// Grab the latest AuthDB revision number.
	latestState, err := model.GetAuthDBSnapshotLatest(ctx)
	if err != nil {
		return nil, errors.Annotate(err,
			"failed to check the latest AuthDB revision").Err()
	}

	if latestState.AuthDBRev == prev.authDBRev {
		logging.Debugf(ctx, "Using cached Permissions from rev %d", prev.authDBRev)
		return prev, nil
	}

	// Fetch all permissions.
	return fetch(ctx)
}

func fetch(ctx context.Context) (snap *PermissionsSnapshot, err error) {
	// This is a potentially slow operation. Capture it in the trace.
	ctx, span := tracer.Start(ctx, "go.chromium.org/luci/auth_service/impl/servers/authdb/fetch")
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}()

	// Transactionally fetch permissions mapping.
	logging.Debugf(ctx, "Fetching permissions from Datastore...")
	err = datastore.RunInTransaction(ctx, func(ctx context.Context) error {
		snap = &PermissionsSnapshot{}

		// Get the AuthReplicationState and all permissions in parallel.
		gr, ctx := errgroup.WithContext(ctx)
		gr.Go(func() (dsErr error) {
			latestState, dsErr := model.GetAuthDBSnapshotLatest(ctx)
			if dsErr != nil {
				return dsErr
			}
			snap.authDBRev = latestState.AuthDBRev
			return nil
		})
		gr.Go(func() (dsErr error) {
			realms, dsErr := model.GetRealms(ctx, snap.authDBRev)
			if dsErr != nil {
				return dsErr
			}
			snap.permissionsMap, dsErr = model.AnalyzePrincipalPermissions(realms)
			if dsErr != nil {
				return dsErr
			}
			return nil
		})

		return gr.Wait()
	}, &datastore.TransactionOptions{ReadOnly: true})

	if err != nil {
		return nil, errors.Annotate(err, "failed to fetch all permissions").Err()
	}

	logging.Debugf(ctx, "Fetched Permissions (rev %d)", snap.authDBRev)
	return snap, nil
}

// RefreshPeriodically runs a loop that periodically refreshes the cached copy
// of Permissions snapshot.
func (cgp *CachingPermissionsProvider) RefreshPeriodically(ctx context.Context) {
	for {
		if r := <-clock.After(ctx, maxStaleness); r.Err != nil {
			return // the context is canceled
		}
		if _, err := cgp.GetAllRealmPermissions(ctx); err != nil {
			logging.Errorf(ctx, "Failed to refresh Permissions: %s", err)
		}
	}
}
