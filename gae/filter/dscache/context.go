// Copyright 2015 The LUCI Authors.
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

package dscache

import (
	"context"

	ds "go.chromium.org/luci/gae/service/datastore"
)

var dsTxnCacheKey = "holds a *dsCache"
var enablementFunctionsKey = "holds []EnablementFunction"
var defaultImpl Cache = memcacheImpl{}

// EnablementFunction is a user-controllable function which calculates if
// dscache should be used for a given key, or not. The provided key will always
// be valid and complete. It should return ok=true if it recognized the Key, and
// false otherwise.
type EnablementFunction func(*ds.Key) (enabled, ok bool)

// FilterRDS installs a caching RawDatastore filter in the context.
//
// It uses the given `impl` to actually do caching. If nil, uses GAE Memcache.
func FilterRDS(ctx context.Context, impl Cache) context.Context {
	if impl == nil {
		impl = defaultImpl
	}
	return ds.AddRawFilters(ctx, func(ctx context.Context, rds ds.RawInterface) ds.RawInterface {
		enablementFns, _ := ctx.Value(&enablementFunctionsKey).([]EnablementFunction)

		sc := &supportContext{
			ds.GetKeyContext(ctx),
			ctx,
			impl,
			enablementFns,
		}

		v := ctx.Value(&dsTxnCacheKey)
		if v == nil {
			return &dsCache{rds, sc}
		}
		return &dsTxnCache{rds, v.(*dsTxnState), sc}
	})
}

// AddEnablementFunctions appends the provided functions to the internal list
// of enablement functions. They are evaluated left to right, bottom to top.
//
// nil functions will cause a panic.
//
// So:
//
//	ctx = AddEnablementFunctions(ctx, A, B, C)
//	ctx = AddEnablementFunctions(ctx, D, E, F)
//
// Would evaluate `D, E, F, A, B, C`
func AddEnablementFunctions(ctx context.Context, fns ...EnablementFunction) context.Context {
	cur, _ := ctx.Value(&enablementFunctionsKey).([]EnablementFunction)
	new := make([]EnablementFunction, 0, len(cur)+len(fns))
	for _, fn := range fns {
		if fn == nil {
			panic("nil function provided to AddEnablementFunctions")
		}
	}
	return context.WithValue(ctx, &enablementFunctionsKey, append(append(new, fns...), cur...))
}
