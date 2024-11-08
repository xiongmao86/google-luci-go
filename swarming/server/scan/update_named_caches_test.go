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
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
)

// TODO: test the ema function.

// X - no bots
// X - 1 bot changed - update oldest
// X - 1 bot changed - new entry gets created
// X - 1 bot changed - not touching already saved - they should be added back
// X - 1 bot many pools should create multiple entities
// X - expired entity should be deleted
// X - expired entries should be removed and entity expiry should follow new oldest if oldest was removed
// X - both same time concurrency
// test the 95%?

func TestNamedCachesAggregator(t *testing.T) {
	t.Parallel()
	testTime := testclock.TestRecentTimeUTC.Round(time.Second)

	ctx := memory.Use(context.Background())
	ctx, tc := testclock.UseTime(ctx, testTime)
	datastore.GetTestable(ctx).Consistent(true)
	datastore.GetTestable(ctx).AutoIndex(true)

	cases := []struct {
		name string
		bots []FakeBot
		// datastore state before operation.
		namedCachesPrevious []*NamedCacheStats
		// datastore state after operation.
		namedCachesAfter []*NamedCacheStats
	}{
		{
			name: "no bots",
		},
		{
			name: "one bot",
			bots: []FakeBot{
				{
					ID: "bot-1",
					Dims: []string{
						"pool:pool-1",
						"os:os-1",
					},
					// cache-2 is a new entry and should be reflected in DS.
					State: []byte(`{
						"named_caches": {
							"cache-1": [
								[
									"Zs",
									26848764602
								],
								1708725132
							],
							"cache-2": [
								[
									"Zs",
									84930485302
								],
								1708725132
							]
						}
					}`),
				},
			},
			namedCachesPrevious: []*NamedCacheStats{
				{
					Key: NamedCacheStatsKey(ctx, "cache-1", "pool-1"),
					OS: []perOSEntry{
						{
							Name:    "os-1",
							Size:    40182097935,
							Updated: testTime,
							Expiry:  testTime.Add(2 * time.Hour * 24),
						},
					},
					Expiry: testTime.Add(2 * time.Hour * 24),
				},
			},
			namedCachesAfter: []*NamedCacheStats{
				{
					Key: NamedCacheStatsKey(ctx, "cache-1", "pool-1"),
					OS: []perOSEntry{
						{
							Name:    "os-1",
							Size:    35737653490,
							Updated: testTime.Add(time.Hour),
							Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
						},
					},
					Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
					Updated: testTime.Add(time.Hour),
				},
				{
					Key: NamedCacheStatsKey(ctx, "cache-2", "pool-1"),
					OS: []perOSEntry{
						{
							Name:    "os-1",
							Size:    84930485302,
							Updated: testTime.Add(time.Hour),
							Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
						},
					},
					Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
					Updated: testTime.Add(time.Hour),
				},
			},
		},
		// {
		// 	// Expired entities and entries should be deleted.
		// 	// We want to test both flows together
		// 	// since the flows are executed concurrently.
		// 	name: "expired entity and expired entry",
		// 	bots: []FakeBot{
		// 		{
		// 			ID: "bot-1",
		// 			Dims: []string{
		// 				"pool:pool-1",
		// 				"os:os-1",
		// 			},
		// 			State: []byte(`{
		// 					"named_caches": {
		// 						"cache-2": [
		// 							[
		// 								"Zs",
		// 								26848764602
		// 							],
		// 							1708725132
		// 						]
		// 					}
		// 				}`),
		// 		},
		// 	},
		// 	namedCachesPrevious: []*NamedCacheStats{
		// 		{
		// 			// Expired entity should be removed from DS.
		// 			Key: NamedCacheStatsKey(ctx, "cache-1", "pool-1"),
		// 			OS: []perOSEntry{
		// 				{
		// 					Name:    "os-1",
		// 					Size:    26848764602,
		// 					Updated: testTime,
		// 					Expiry:  testTime.Add(-2 * time.Hour * 24),
		// 				},
		// 			},
		// 			Expiry: testTime.Add(-2 * time.Hour * 24),
		// 		},
		// 		{
		// 			Key: NamedCacheStatsKey(ctx, "cache-2", "pool-1"),
		// 			OS: []perOSEntry{
		// 				{
		// 					Name:    "os-1",
		// 					Size:    25848764602,
		// 					Updated: testTime,
		// 					Expiry:  testTime.Add(2 * time.Hour * 24),
		// 				},
		// 				{
		// 					Name:    "os-2",
		// 					Size:    26848764602,
		// 					Updated: testTime,
		// 					// Entity expiry should be set to new oldest entry.
		// 					Expiry: testTime.Add(time.Hour * 24),
		// 				},
		// 				// Expired entry should be removed.
		// 				{
		// 					Name:    "os-3",
		// 					Size:    26848764602,
		// 					Updated: testTime,
		// 					Expiry:  testTime.Add(-2 * time.Hour * 24),
		// 				},
		// 			},
		// 			Expiry: testTime.Add(-2 * time.Hour * 24),
		// 		},
		// 	},
		// 	namedCachesAfter: []*NamedCacheStats{
		// 		{
		// 			Key: NamedCacheStatsKey(ctx, "cache-2", "pool-1"),
		// 			OS: []perOSEntry{
		// 				{
		// 					Name:    "os-1",
		// 					Size:    26182097935,
		// 					Updated: testTime.Add(1 * time.Hour),
		// 					Expiry:  testTime.Add(8*time.Hour*24 + 1*time.Hour),
		// 				},
		// 				{
		// 					Name:    "os-2",
		// 					Size:    26848764602,
		// 					Updated: testTime,
		// 					Expiry:  testTime.Add(time.Hour * 24),
		// 				},
		// 			},
		// 			Expiry:  testTime.Add(time.Hour * 24),
		// 			Updated: testTime.Add(1 * time.Hour),
		// 		},
		// 	},
		// },
		// {
		// 	name: "many bots with many pools",
		// 	bots: []FakeBot{
		// 		{
		// 			ID: "bot-1",
		// 			Dims: []string{
		// 				"pool:pool-10",
		// 				"pool:pool-20",
		// 				"os:os-1",
		// 			},
		// 			State: []byte(`{
		// 				"named_caches": {
		// 					"cache-10": [
		// 						[
		// 							"Zs",
		// 							26848764602
		// 						],
		// 						1708725132
		// 					],
		// 					"cache-20": [
		// 						[
		// 							"Zs",
		// 							84930485302
		// 						],
		// 						1708725132
		// 					]
		// 				}
		// 			}`),
		// 		},
		// 		{
		// 			ID: "bot-2",
		// 			Dims: []string{
		// 				"pool:pool-10",
		// 				"pool:pool-20",
		// 				"os:os-2",
		// 			},
		// 			State: []byte(`{
		// 				"named_caches": {
		// 					"cache-10": [
		// 						[
		// 							"Zs",
		// 							26848764602
		// 						],
		// 						1708725132
		// 					],
		// 					"cache-20": [
		// 						[
		// 							"Zs",
		// 							84930485302
		// 						],
		// 						1708725132
		// 					],
		// 					"cache-30": [
		// 						[
		// 							"Zs",
		// 							50930485302
		// 						],
		// 						1708725132
		// 					]
		// 				}
		// 			}`),
		// 		},
		// 		{
		// 			ID: "bot-3",
		// 			Dims: []string{
		// 				"pool:pool-10",
		// 				"os:os-1",
		// 			},
		// 			State: []byte(`{
		// 				"named_caches": {
		// 					"cache-10": [
		// 						[
		// 							"Zs",
		// 							88848764602
		// 						],
		// 						1708725132
		// 					],
		// 					"cache-20": [
		// 						[
		// 							"Zs",
		// 							64930485302
		// 						],
		// 						1708725132
		// 					]
		// 				}
		// 			}`),
		// 		},
		// 	},
		// 	namedCachesAfter: []*NamedCacheStats{
		// 		{
		// 			Key: NamedCacheStatsKey(ctx, "cache-10", "pool-10"),
		// 			OS: []perOSEntry{
		// 				{
		// 					Name:    "os-1",
		// 					Size:    88848764602,
		// 					Updated: testTime.Add(time.Hour),
		// 					Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
		// 				},
		// 				{
		// 					Name:    "os-2",
		// 					Size:    26848764602,
		// 					Updated: testTime.Add(time.Hour),
		// 					Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
		// 				},
		// 			},
		// 			Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
		// 			Updated: testTime.Add(time.Hour),
		// 		},
		// 		{
		// 			Key: NamedCacheStatsKey(ctx, "cache-20", "pool-10"),
		// 			OS: []perOSEntry{
		// 				{
		// 					Name:    "os-1",
		// 					Size:    84930485302,
		// 					Updated: testTime.Add(time.Hour),
		// 					Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
		// 				},
		// 				{
		// 					Name:    "os-2",
		// 					Size:    84930485302,
		// 					Updated: testTime.Add(time.Hour),
		// 					Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
		// 				},
		// 			},
		// 			Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
		// 			Updated: testTime.Add(time.Hour),
		// 		},
		// 		{
		// 			Key: NamedCacheStatsKey(ctx, "cache-10", "pool-20"),
		// 			OS: []perOSEntry{
		// 				{
		// 					Name:    "os-1",
		// 					Size:    26848764602,
		// 					Updated: testTime.Add(time.Hour),
		// 					Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
		// 				},
		// 				{
		// 					Name:    "os-2",
		// 					Size:    26848764602,
		// 					Updated: testTime.Add(time.Hour),
		// 					Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
		// 				},
		// 			},
		// 			Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
		// 			Updated: testTime.Add(time.Hour),
		// 		},
		// 		{
		// 			Key: NamedCacheStatsKey(ctx, "cache-20", "pool-20"),
		// 			OS: []perOSEntry{
		// 				{
		// 					Name:    "os-1",
		// 					Size:    84930485302,
		// 					Updated: testTime.Add(time.Hour),
		// 					Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
		// 				},
		// 				{
		// 					Name:    "os-2",
		// 					Size:    84930485302,
		// 					Updated: testTime.Add(time.Hour),
		// 					Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
		// 				},
		// 			},
		// 			Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
		// 			Updated: testTime.Add(time.Hour),
		// 		},
		// 		{
		// 			Key: NamedCacheStatsKey(ctx, "cache-30", "pool-10"),
		// 			OS: []perOSEntry{
		// 				{
		// 					Name:    "os-2",
		// 					Size:    50930485302,
		// 					Updated: testTime.Add(time.Hour),
		// 					Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
		// 				},
		// 			},
		// 			Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
		// 			Updated: testTime.Add(time.Hour),
		// 		},
		// 		{
		// 			Key: NamedCacheStatsKey(ctx, "cache-30", "pool-20"),
		// 			OS: []perOSEntry{
		// 				{
		// 					Name:    "os-2",
		// 					Size:    50930485302,
		// 					Updated: testTime.Add(time.Hour),
		// 					Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
		// 				},
		// 			},
		// 			Expiry:  testTime.Add(8*time.Hour*24 + time.Hour),
		// 			Updated: testTime.Add(time.Hour),
		// 		},
		// 	},
		// },
	}
	// Ensure update times are in the past.
	tc.Add(time.Hour)
	for _, cs := range cases {
		t.Run(cs.name, func(t *testing.T) {
			// t.Parallel()

			// Set ds state.
			if err := datastore.Put(ctx, cs.namedCachesPrevious); err != nil {
				t.Fatal(err)
			}
			// Run operation.
			if err := RunBotVisitor(ctx, &NamedCachesAggregator{}, cs.bots); err != nil {
				t.Fatal(err)
			}
			// Retrieve new state.
			toGet := extractKeys(cs.namedCachesAfter)
			if err := datastore.Get(ctx, toGet); err != nil {
				t.Fatal(err)
			}

			// Check deleted entities.
			for _, d := range deletedEntries(cs.namedCachesPrevious, cs.namedCachesAfter) {
				if err := datastore.Get(ctx, d); err != datastore.ErrNoSuchEntity {
					t.Fatal(err)
				}
			}

			if diff := cmp.Diff(cs.namedCachesAfter, toGet, cmpopts.EquateEmpty(), cmpopts.SortSlices(func(a, b perOSEntry) bool {
				return a.Name < b.Name
			})); diff != "" {
				t.Errorf("unexpected diff (-want +got): %s", diff)
			}

		})
	}
}

func TestEMACompute(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		current  int64
		previous int64
		want     int64
	}{
		{
			name:     "first value",
			current:  100,
			previous: 0,
			want:     100,
		},
		{
			name:     "second value",
			current:  110,
			previous: 100,
			want:     103,
		},
		{
			name:     "third value",
			current:  120,
			previous: 103,
			want:     108,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			// modifying smoothingPeriod will affect this test.
			got := emaCompute(c.current, c.previous)
			if got != c.want {
				t.Errorf("emaCompute(%d, %d) = %d; want %d", c.current, c.previous, got, c.want)
			}
		})
	}
}

func extractKeys(stats []*NamedCacheStats) []*NamedCacheStats {
	keys := make([]*NamedCacheStats, len(stats))
	for i, stat := range stats {
		keys[i] = &NamedCacheStats{
			Key: stat.Key,
		}
	}
	return keys
}

func deletedEntries(prev, curr []*NamedCacheStats) []*NamedCacheStats {
	var deleted []*NamedCacheStats
	for _, elem := range prev {
		if !slices.ContainsFunc(curr, func(e *NamedCacheStats) bool {
			return e.Key.Equal(elem.Key)
		}) {
			// This elem has been deleted.
			deleted = append(deleted, elem)
		}
	}
	return deleted
}
