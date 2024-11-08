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

package scan

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"time"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/sync/parallel"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/swarming/server/model"
)

const (
	// smoothingPeriod can be adjusted to influence the EMA.
	// Shorter period reacts more quickly to recent price changes,
	// while longer periods provide smoother trends.
	smoothingPeriod = 5
	// namedCachesExpiryTime is how long named cache stats are kept in datastore.
	// Both entities and perOSEntries share the same expiry delay.
	// Set to 8 days.
	namedCachesExpiryTime = 8 * time.Hour * 24
)

// NamedCachesAggregator is a BotVisitor that collects
// all named caches present on the bot and their respective sizes.
type NamedCachesAggregator struct {
	shards []*namedCachesAggregatorShardState
}

var _ BotVisitor = (*NamedCachesAggregator)(nil)

// Prepare prepares the visitor to use `shards` parallel queries.
//
// Part of BotVisitor interface.
func (a *NamedCachesAggregator) Prepare(ctx context.Context, shards int) {
	a.shards = make([]*namedCachesAggregatorShardState, shards)
	for i := range a.shards {
		a.shards[i] = newNamedCachesAggregatorShardState()
	}
}

// Visit is called for every bot.
//
// Part of BotVisitor interface.
func (a *NamedCachesAggregator) Visit(ctx context.Context, shard int, bot *model.BotInfo) {
	a.shards[shard].collect(ctx, bot)
}

// Finalize is called once the scan is done.
//
// Part of BotVisitor interface.
func (a *NamedCachesAggregator) Finalize(ctx context.Context, scanErr error) error {
	// Skip updating NamedCaches if the scan did not finish properly.
	if scanErr != nil {
		return nil
	}

	// Merge all shards together.
	merged := a.shards[0]
	for _, shard := range a.shards[1:] {
		merged.mergeFrom(shard)
	}

	// Store all the NamedCacheStats entities updated during this cron run.
	// Result is pushed in Datastore.
	var toPut []*NamedCacheStats

	//
	for statKey, oses := range merged.namedCacheMap {
		now := clock.Now(ctx)
		expiry := now.Add(namedCachesExpiryTime)
		// Store all non-expired PerOSEntries for this entity.
		perOSEntryMap := make(map[string]perOSEntry, len(oses))

		ncs := &NamedCacheStats{
			Key: NamedCacheStatsKey(ctx, statKey.cache, statKey.pool),
		}
		// New NamedCaches are not yet stored in datastore. Ignore the error in this case.
		if err := datastore.Get(ctx, ncs); err != nil && err != datastore.ErrNoSuchEntity {
			return errors.Annotate(err, "fetching NamedCacheStats entity: %s:%s", statKey.pool, statKey.cache).Err()
		}

		//
		for os, sizes := range oses {
			// Calculate hint based on the 95th percentile.
			slices.Sort(sizes)
			hint := sizes[int(float32(len(sizes))*0.95)]

			// Compute EMA only if there is a previous average.
			if index := perOSEntryIndex(os, ncs.OS); index != -1 {
				hint = emaCompute(hint, ncs.OS[index].Size)
			}

			perOSEntryMap[os] = perOSEntry{
				Name:    os,
				Size:    hint,
				Updated: now,
				Expiry:  expiry,
			}
		}
		// Keep track of oldest non-expired entry expiry.
		// This is useful if the current oldest entry is expired and needs to be deleted.
		oldest := now.Add(namedCachesExpiryTime)
		// Add any non-expired PerOSEntries that were not updated by this cron run.
		for _, entry := range ncs.OS {
			if _, ok := perOSEntryMap[entry.Name]; !ok && entry.Expiry.After(now) {
				perOSEntryMap[entry.Name] = entry
				if entry.Expiry.Before(oldest) {
					oldest = entry.Expiry
				}
			}
		}

		// Update entity fields.
		ncs.Updated = now
		ncs.Expiry = oldest
		ncs.OS = getValues(perOSEntryMap)

		toPut = append(toPut, ncs)
	}

	if err := datastore.Put(ctx, toPut); err != nil {
		return errors.Annotate(err, "updating NamedCacheStats entities").Err()
	}

	// Fetch expired entities.
	// An expired entity means that some of the PerOSEntries
	// of this entity are expired.
	var toDelete []*NamedCacheStats
	var toPatch []*NamedCacheStats
	q := datastore.NewQuery("NamedCacheStats").Lt("expiry", clock.Now(ctx))
	err := datastore.Run(ctx, q, func(stat *NamedCacheStats) error {
		// Remove the expired PerOSEntries.
		stat.OS = slices.DeleteFunc(stat.OS, func(entry perOSEntry) bool {
			return entry.Expiry.Before(clock.Now(ctx))
		})
		if len(stat.OS) > 0 {
			toPatch = append(toPatch, stat)
		} else {
			toDelete = append(toDelete, stat)
		}
		return nil
	})
	if err != nil {
		return errors.Annotate(err, "fetching expired NamedCacheStats entities").Err()
	}

	// toPut and toDelete can get very big.
	// However, it seems like the datastore library handles this natively.
	// No need to batch the requests.
	// See 895bf598005876bef4b9b69f71f4330a111de30c:infra/go/src/go.chromium.org/luci/gae/service/datastore/context.go;l=123-125
	return parallel.FanOutIn(func(workC chan<- func() error) {
		workC <- func() error {
			return datastore.Put(ctx, toPatch)
		}
		workC <- func() error {
			return datastore.Delete(ctx, toDelete)
		}
	})
}

////////////////////////////////////////////////////////////////////////////////////////////

type namedCachesAggregatorShardState struct {
	// The list of all observed cache sizes grouped by (cache name, pool) -> (os) -> size.
	namedCacheMap map[namedCacheKey]map[string][]int64
}

type namedCacheKey struct {
	cache string
	pool  string
}

func (s *namedCachesAggregatorShardState) collect(ctx context.Context, bot *model.BotInfo) {
	// TODO: should we use a timeout for old bots? - yes clean up unused named caches
	os := getOSFamily(bot.DimensionsByKey("os"))
	// A bot can have more than one pool.
	pools := bot.DimensionsByKey("pool")
	// Discard bots unassigned to pools to be consistent with Python implementation.
	if len(pools) == 0 {
		return
	}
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
		return
	}
	for cache, entry := range botState.NamedCaches {
		if size, ok := extractCacheSize(entry); ok {
			for _, pool := range pools {
				if _, ok := s.namedCacheMap[namedCacheKey{cache, pool}]; !ok {
					s.namedCacheMap[namedCacheKey{cache, pool}] = map[string][]int64{}
				}
				oses := s.namedCacheMap[namedCacheKey{cache, pool}]
				oses[os] = append(oses[os], size)
			}
		} else {
			logging.Warningf(ctx, "Bad cache entry for bot %q: %s", bot.BotID(), cache)
		}
	}
}

func (s *namedCachesAggregatorShardState) mergeFrom(another *namedCachesAggregatorShardState) {
	for key, oses := range another.namedCacheMap {
		for os, sizes := range oses {
			if _, ok := s.namedCacheMap[key]; !ok {
				s.namedCacheMap[key] = map[string][]int64{}
			}
			s.namedCacheMap[key][os] = append(s.namedCacheMap[key][os], sizes...)
		}
	}
}

func newNamedCachesAggregatorShardState() *namedCachesAggregatorShardState {
	return &namedCachesAggregatorShardState{
		namedCacheMap: map[namedCacheKey]map[string][]int64{},
	}
}

// getValues returns the values of the given map of PerOSEntry as a slice.
func getValues(osMap map[string]perOSEntry) []perOSEntry {
	entries := make([]perOSEntry, 0, len(osMap))
	for _, entry := range osMap {
		entries = append(entries, entry)
	}
	return entries
}

// perOSEntryIndex returns the index of the perOSEntry with the given OS name.
// Returns -1 if not found.
func perOSEntryIndex(os string, entries []perOSEntry) int {
	return slices.IndexFunc(entries, func(e perOSEntry) bool {
		return e.Name == os
	})
}

// emaCompute computes the exponential moving average (EMA) of the current and
// previous EMA values. It uses a smoothing factor derived from smoothingPeriod.
func emaCompute(current int64, previousEMA int64) int64 {
	if previousEMA == 0 {
		return current
	}
	// Smoothing factor.
	alpha := 2 / (float64(smoothingPeriod + 1))
	return int64(float64(current)*alpha + float64(previousEMA)*(1-alpha))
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
	return 0, false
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

// NamedCacheStats contains cache size hints for some (pool, cache) pair.
type NamedCacheStats struct {
	// Key identifies the pool and the cache, see namedCacheStatsKey(...).
	Key *datastore.Key `gae:"$key"`
	// OS is per-OS entries with cache size hint for that OS.
	OS []perOSEntry `gae:"os,noindex"`
	// Expiry is when this entity can be deleted.
	// Expiry corresponds to the oldest entry expiry.
	Expiry time.Time `gae:"expiry"`
	// Extra are entity properties that didn't match any declared ones above.
	Extra datastore.PropertyMap `gae:"-,extra"`
	// Updated is when this entity was updated the last time.
	Updated time.Time `gae:"updated,noindex"`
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

func NamedCacheStatsKey(ctx context.Context, cache, pool string) *datastore.Key {
	return datastore.NewKey(ctx, "NamedCacheStats", pool+":"+cache, 0, nil)
}
