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

package buildcron

import (
	"context"
	"time"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/buildbucket/appengine/internal/buildid"
	"go.chromium.org/luci/buildbucket/appengine/model"
)

// buildKeyByAge returns a datastore key for a given age old Build.
func buildKeyByAge(ctx context.Context, age time.Duration) *datastore.Key {
	now := clock.Now(ctx)

	// the low time yields the high ID.
	// i.e., 1st param yields 2nd element in the return tuple.
	_, idHigh := buildid.IDRange(
		now.Add(-age), /* low time */
		now,           /* high time */
	)
	return datastore.KeyForObj(ctx, &model.Build{ID: idHigh})
}

// DeleteOldBuilds deletes builds that were created longer than
// model.BuildStorageDuration ago.
func DeleteOldBuilds(ctx context.Context) error {
	var bs []*model.Build
	q := datastore.NewQuery(model.BuildKind).Gt("__key__", buildKeyByAge(ctx, model.BuildStorageDuration))
	if err := datastore.GetAll(ctx, q.Limit(512).KeysOnly(true), &bs); err != nil {
		return errors.Annotate(err, "fetching old builds to remove").Err()
	}

	if len(bs) > 0 {
		switch err := datastore.Delete(ctx, bs); err {
		case nil:
			logging.Infof(ctx, "Removed %d of old builds successfully", len(bs))
		case datastore.ErrNoSuchEntity:
			// This is being executed by multiple crons?
			// Ignore it. Maybe, they are from canary and prod traffic.
			logging.Infof(ctx, "Skipped removing %d old builds due to ErrNoSuchEntity.", len(bs))
		default:
			return errors.Annotate(err, "deleting %d old builds", len(bs)).Err()
		}
	}
	return nil
}
