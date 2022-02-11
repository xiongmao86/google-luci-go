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

	"golang.org/x/sync/errgroup"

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

func deleteBuilds(ctx context.Context, keys []*datastore.Key) error {
	if len(keys) == 0 {
		return nil
	}
	// flattern first w/o filtering to calculate how many builds were actually
	// removed.
	nFailed := 0
	err := errors.Flatten(datastore.Delete(ctx, keys))
	if err != nil {
		nFailed = len(err.(errors.MultiError))
		// ignore it; multiple crons are running??
		err = errors.Filter(err, datastore.ErrNoSuchEntity)
		err = errors.Flatten(err)
	}
	if err == nil {
		logging.Infof(ctx, "Removed %d old builds successfully", len(keys)-nFailed)
	}
	return err
}

// DeleteOldBuilds deletes builds that were created longer than
// model.BuildStorageDuration ago.
func DeleteOldBuilds(ctx context.Context) error {
	bufSize := 128
	ch := make(chan *datastore.Key, bufSize)
	eg, ctx := errgroup.WithContext(ctx)

	eg.Go(func() error {
		defer close(ch)
		q := datastore.NewQuery(model.BuildKind).
			Gt("__key__", buildKeyByAge(ctx, model.BuildStorageDuration)).
			KeysOnly(true)
		return datastore.RunBatch(ctx, int32(bufSize), q, func(k *datastore.Key) error {
			ch <- k
			return nil
		})
	})

	eg.Go(func() error {
		bks := make([]*datastore.Key, 0, bufSize)
		for {
			bk, ok := <-ch
			if !ok {
				return deleteBuilds(ctx, bks)
			}
			bks = append(bks, bk)
			if len(bks) == bufSize {
				if err := deleteBuilds(ctx, bks); err != nil {
					return err
				}
				bks = bks[:0]
			}
		}
	})

	return eg.Wait()
}
