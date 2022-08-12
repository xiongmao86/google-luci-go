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

package quota

import (
	"context"

	"github.com/gomodule/redigo/redis"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/quota/lua"
	"go.chromium.org/luci/server/redisconn"
)

// ErrInsufficientQuota is returned by UpdateQuota when the updates were not
// applied due to insufficient quota.
var ErrInsufficientQuota = errors.New("insufficient quota")

var updateAccountsScript = func() *redis.Script {
	asset := lua.GetAssetString("update-accounts.lua")
	if asset == "" {
		panic(errors.New("quota: unable to read update-accounts.lua"))
	}
	return redis.NewScript(-1, asset)
}()

type PolicyRef struct {
	Namespace string
	Version   string
	Name      string
}

func Adjust(ctx context.Context, requestID string, ops ...Op) error {
	conn, err := redisconn.Get(ctx)
	if err != nil {
		return errors.Annotate(err, "quota.Atomically: unable to get redisconn").Err()
	}
	defer func() {
		if err := conn.Close(); err != nil {
			logging.Errorf(ctx, "quota.Atomically: unable to close redis connection: %s", err)
		}
	}()

	// TODO(iannucci): include current identity in requestIDkey.

	// KEYS
	//   1 - The requestID key
	//   2,policiesAccountsIdx - The policy keys
	//   policiesAccountsIdx+1,#KEYS - The account keys
	//
	// ARGV:
	//   1 - requestIDExpiration
	//   2 - policiesAccountsIdx
	//   3 - ops (see below)

	return nil
}
