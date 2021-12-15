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

package quota

import (
	"context"
	"strings"
	"time"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"

	"go.chromium.org/luci/server/quota/config"
	"go.chromium.org/luci/server/quota/database"
	pb "go.chromium.org/luci/server/quota/proto"
)

var cfgKey = "cfg"

// WithConfig returns a context.Context directing this package to use the given
// config.Interface.
func WithConfig(ctx context.Context, cfg config.Interface) context.Context {
	return context.WithValue(ctx, &cfgKey, cfg)
}

func getConfig(ctx context.Context) config.Interface {
	return ctx.Value(&cfgKey).(config.Interface)
}

var dbKey = "db"

// WithDatabase returns a context.Context directing this package to use the
// given quotacdb.Interface.
func WithDatabase(ctx context.Context, db database.Interface) context.Context {
	return context.WithValue(ctx, &dbKey, db)
}

func getDatabase(ctx context.Context) database.Interface {
	return ctx.Value(&dbKey).(database.Interface)
}

type Options struct {
	// User is a value to substitute for ${user} in policy names.
	// Policy defaults are sourced from the unsubstituted name.
	User string
}

// UpdateQuota updates the given quota entries atomically.
//
// Panics if config.Interface and database.Interface are not available in the
// given context.Context (see WithConfig and WithDatabase).
func UpdateQuota(ctx context.Context, updates map[string]int64, opts *Options) error {
	now := clock.Now(ctx)
	cfg := getConfig(ctx)
	db := getDatabase(ctx)

	ents := make([]string, len(updates))
	defs := make(map[string]*pb.Policy, len(updates))
	adjs := make(map[string]int64, len(updates))

	i := 0
	for pol, val := range updates {
		ents[i] = pol
		if strings.Contains(pol, "${user}") {
			if opts == nil || opts.User == "" {
				return errors.Reason("attempted to update %q without specifying user", pol).Err()
			}
			ents[i] = strings.ReplaceAll(pol, "${user}", opts.User)
		}
		def, err := cfg.Get(ctx, pol)
		if err != nil {
			return errors.Annotate(err, "fetching config").Err()
		}
		defs[ents[i]] = def
		adjs[ents[i]] = val
		i++
	}

	return db.Tx(ctx, ents, func(ctx context.Context, p string, q *database.Quota) error {
		if q.Name == "" {
			q.Name = p
			q.Resources = defs[p].Resources
			q.Updated = now
		}

		if q.Updated.After(now) {
			return errors.Reason("last update for %q was in the future", p).Err()
		}

		q.Resources += int64(now.Sub(q.Updated)/time.Second) * defs[p].Replenishment
		if q.Resources >= defs[p].Resources {
			q.Resources = defs[p].Resources
		}

		if q.Resources+adjs[p] < 0 {
			return errors.Reason("insufficient resources to update %q", p).Err()
		}

		q.Resources += adjs[p]
		if q.Resources >= defs[p].Resources {
			q.Resources = defs[p].Resources
		}
		q.Updated = now
		return nil
	})
}
