// Copyright 2024 The LUCI Authors.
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

// Package namedcaches implements aggregation of named caches sizes.
//
// It implements a mechanism that can estimate a named cache size (given a pool,
// the OS and the cache name). Such size hints are passed to bots when they
// launch tasks. This gives bots ability to estimate how much disk space they
// will need to run the task. If they don't have enough free space, they will
// cleanup older unused caches first.
//
// Internally we maintain an exponential moving average of 95th percentile of
// the cache size distribution across the fleet (based on cache sizes reported
// by bots as part of their state).
package namedcaches

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/swarming/server/model"
)

// NamedCacheStats contains cache size hints for some (pool, cache) pair.
type NamedCacheStats struct {
	// Key identifies the pool and the cache, see namedCacheStatsKey(...).
	Key *datastore.Key `gae:"$key"`
	// OS is per-OS entries with cache size hint for that OS.
	OS []perOSEntry `gae:"os,noindex"`
	// Expiry is when this entity can be deleted.
	Expiry time.Time `gae:"expiry,noindex"`
	// Extra are entity properties that didn't match any declared ones above.
	Extra datastore.PropertyMap `gae:"-,extra"`
}

// perOSEntry contains the cache size hint for some concrete OS family.
type perOSEntry struct {
	// Name is the OS family name, e.g. "Windows". See getOSFamily(...).
	Name string `gae:"name,noindex"`
	// Size is the current estimate of the cache size for this OS in bytes.
	Size int64 `gae:"size,noindex"`
	// Updated is when this entry was updated the last time.
	Updated time.Time `gae:"updated,noindex"`
	// Expiry is when this entry can be deleted.
	Expiry time.Time `gae:"expiry,noindex"`
}

// Update is called via cron to update all cache size hints for given pools.
func Update(ctx context.Context, pools []string) error {
	eg, ctx := errgroup.WithContext(ctx)
	eg.SetLimit(20) // to avoid hitting OOMs

	var errs errors.MultiError
	var errM sync.Mutex

	for _, pool := range pools {
		pool := pool
		eg.Go(func() error {
			if err := updateOnePool(ctx, pool); err != nil {
				logging.Errorf(ctx, "When updating pool %q: %s", pool, err)
				errM.Lock()
				errs = append(errs, err)
				errM.Unlock()
			}
			return nil
		})
	}

	_ = eg.Wait()
	return errs.AsError()
}

// updateOnePool updates cache size hints for a single pool.
func updateOnePool(ctx context.Context, pool string) error {
	// Bots last seen before this time are ignored, they are very dead.
	var tooOldCutoff = clock.Now(ctx).Add(-4 * time.Hour)

	// The list of all observed cache sizes groups by (os, cache name).
	type statKey struct {
		os    string
		cache string
	}
	stats := map[statKey][]int64{}

	// Walk over all bots in the pool and collect all named cache sizes.
	q := model.FilterByPool(model.BotInfoQuery(), pool)
	err := datastore.Run(ctx, q, func(bot *model.BotInfo) error {
		if !bot.LastSeen.IsSet() || bot.LastSeen.Get().Before(tooOldCutoff) {
			return nil // too old
		}
		if len(bot.State) == 0 {
			return nil // too new, didn't report the state yet
		}

		os := getOSFamily(bot.DimenionsByKey("os"))

		// Relevant bot state entry looks like this:
		//
		// "named_caches": {
		//   "git": [
		//     [
		//       "Zs",
		//       26848764602
		//     ],
		//     1708725132
		//   ],
		//   ...
		// }
		//
		// We are after the first number (i.e. 26848764602). Unfortunately this
		// structure can't be represented by a Go type, we'll have to use `any`.
		// To avoid loosing precision, we also will have to ask JSON decoder to
		// unmarshal numbers as json.Number (instead of a float).
		var botState struct {
			NamedCaches map[string]any `json:"named_caches"`
		}
		dec := json.NewDecoder(bytes.NewReader(bot.State))
		dec.UseNumber()
		if err := dec.Decode(&botState); err != nil {
			logging.Warningf(ctx, "Bad state for bot %q: %s", bot.BotID(), err)
			return nil
		}
		for cache, entry := range botState.NamedCaches {
			if size, ok := extractCacheSize(entry); ok {
				stats[statKey{os, cache}] = append(stats[statKey{os, cache}], size)
			} else {
				logging.Warningf(ctx, "Bad cache entry for bot %q: %s", bot.BotID(), cache)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	// For each (os, cache) pair, calculate ~95th percentile of cache size
	// distributions. Group them by the cache name in preparation for updating
	// datastore.
	hints := map[string][]perOSEntry{}
	for key, sizes := range stats {
		slices.Sort(sizes)
		hints[key.cache] = append(hints[key.cache], perOSEntry{
			Name: key.os,
			Size: sizes[int(float32(len(sizes))*0.95)],
		})
		logging.Infof(ctx, "%s %s %s: %d", pool, key.os, key.cache, sizes[int(float32(len(sizes))*0.95)])
	}

	// TODO

	return nil
}

// getOSFamily returns the OS family given "os" dimension values.
func getOSFamily(oses []string) string {
	if len(oses) == 0 {
		return "Unknown"
	}
	for _, known := range []string{"Windows", "Mac", "Android", "Linux"} {
		if slices.Contains(oses, known) {
			return known
		}
	}
	return slices.Min(oses)
}

// extractCacheSize extracts cache size from "named_caches" state entry.
//
// It takes e.g. JSON-decoded `[["Zs", 26848764602], 1708725132]` and returns
// 26848764602.
func extractCacheSize(entry any) (int64, bool) {
	list, ok := entry.([]any)
	if !ok || len(list) != 2 {
		return 0, false
	}
	deeper, ok := list[0].([]any)
	if !ok || len(deeper) != 2 {
		return 0, false
	}
	size, ok := deeper[1].(json.Number)
	if !ok {
		return 0, false
	}
	if val, err := size.Int64(); err == nil {
		return val, true
	}
	if val, err := size.Float64(); err == nil {
		return int64(val), true
	}
	return 0, false
}
