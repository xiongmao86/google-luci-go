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

package tryjob

import (
	"context"
	"fmt"

	"github.com/gomodule/redigo/redis"
	"go.chromium.org/luci/server/redisconn"
)

// Prefix external ids with this to generate redis keys.
const tryjobRedisPrefix = "Tryjob"

func CheckRelevant(ctx context.Context, ExternalID int64) (bool, error) {
	conn, err := redisconn.Get(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	ret, err := redis.Bool(conn.Do("GET", tryjobRedisKey(ExternalID)))
	if err == redis.ErrNil {
		return false, nil
	}
	return ret, err
}

func tryjobRedisKey(p int64) string {
	return fmt.Sprintf("%s:%d", tryjobRedisPrefix, p)
}
