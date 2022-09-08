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

package testutil

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/gomodule/redigo/redis"
	quota "go.chromium.org/luci/server/quotabeta"
	quotapb "go.chromium.org/luci/server/quotabeta/proto"
	"go.chromium.org/luci/server/quotabeta/quotaconfig"
	"go.chromium.org/luci/server/redisconn"

	. "github.com/smartystreets/goconvey/convey"
)

// DefaultQuotaContext adds generous default quota for the wildcard user.
func DefaultQuotaContext(ctx context.Context, t *testing.T) context.Context {
	// Create a miniredis instance for the luci-quota library to use.
	// Arguably it would be better to stub out the quota implementation
	// entirely, but that's not cleanly supported by luci-quota.
	s, err := miniredis.Run()
	So(err, ShouldBeNil)
	t.Cleanup(s.Close)
	ctx = redisconn.UsePool(ctx, &redis.Pool{
		Dial: func() (redis.Conn, error) {
			return redis.Dial("tcp", s.Addr())
		},
	})
	// Use a simple quota config that grants a generous 1k RPCs (per 10
	// minutes) to every 'user', which should be plenty for unit tests.
	quotacfg, err := quotaconfig.NewMemory(context.Background(), []*quotapb.Policy{
		{
			Name:          "rpc_10min/${user}",
			Resources:     1000,
			Replenishment: 20,
		},
	})
	So(err, ShouldBeNil)
	ctx = quota.Use(ctx, quotacfg)

	return ctx
}
