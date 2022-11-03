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

// Package quotakeys has utility functions for generating internal quota Redis
// keys.
package quotakeys

import (
	"strings"

	"go.chromium.org/luci/common/errors"
)

// QuotaFieldDelim is used to delimit sections of keys which are user provided values.
//
// NOTE: this is ascii85-safe.
const QuotaFieldDelim = "~"

// redisKeyPrefix is the prefix used used by ALL Redis keys in this module.
//
// It'll be repeated many times in the db, so we picked `"a` (i.e quote-ah)...
// Unique? Short? Cute? Obscure? Yes.
const redisKeyPrefix = `"a`

// parseRedisKey will parse a quota library redis key, and return all the
// sections, stripping the RedisKeyPrefix if present.
func parseRedisKey(key, prefix string, expectedSections int) ([]string, error) {
	if !strings.HasPrefix(key, prefix) {
		return nil, errors.New("incorrect prefix")
	}
	ret := strings.Split(key[len(prefix):], QuotaFieldDelim)
	if len(ret) != expectedSections {
		return nil, errors.Reason("incorrect number of sections: %d != %d", len(ret), expectedSections).Err()
	}
	return ret, nil
}
