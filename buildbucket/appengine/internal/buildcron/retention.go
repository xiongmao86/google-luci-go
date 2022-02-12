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
	"go.chromium.org/luci/common/sync/parallel"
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

func deleteBuilds(ctx context.Context, keys []*datastore.Key) error {
	if len(keys) == 0 {
		return nil
	}
	// flatten first w/o filtering to calculate how many builds were actually
	// removed.
	allErrs := 0
	badErrs := 0
	err := errors.Flatten(datastore.Delete(ctx, keys))
	if err != nil {
		allErrs = len(err.(errors.MultiError))
		// ignore it; multiple crons are running??
		err = errors.Filter(err, datastore.ErrNoSuchEntity)
		err = errors.Flatten(err)
		badErrs = len(err.(errors.MultiError))
	}
	if allErrs < len(keys) {
		logging.Infof(ctx, "Removed %d out of %d builds (%d errors, %d already gone)",
			len(keys)-(allErrs-badErrs), len(keys), badErrs, allErrs-badErrs)
	}
	return err
}

// DeleteOldBuilds deletes builds that were created longer than
// model.BuildStorageDuration ago.
func DeleteOldBuilds(ctx context.Context) error {
	const bufSize = 128
	ch := make(chan *datastore.Key, bufSize)
	q := datastore.NewQuery(model.BuildKind).
		Gt("__key__", buildKeyByAge(ctx, model.BuildStorageDuration)).
		KeysOnly(true)

	return parallel.WorkPool(4, func(workC chan<- func() error) {
		workC <- func() error {
			defer close(ch)
			return datastore.RunBatch(ctx, int32(bufSize), q, func(k *datastore.Key) error {
				ch <- k
				return nil
			})
		}

		bks := make([]*datastore.Key, 0, bufSize)
		for bk := range ch {
			bks = append(bks, bk)
			if len(bks) == bufSize {
				toDelete := bks
				workC <- func() error { return deleteBuilds(ctx, toDelete) }
				bks = make([]*datastore.Key, 0, bufSize)
			}
		}
		if len(bks) > 0 {
			workC <- func() error { return deleteBuilds(ctx, bks) }
		}
	})
}
