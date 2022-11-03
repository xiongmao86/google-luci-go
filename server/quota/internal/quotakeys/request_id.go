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

package quotakeys

import (
	"strings"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/errors"
)

const requestDedupKeyPrefix = redisKeyPrefix + QuotaFieldDelim + "r" + QuotaFieldDelim

// ParseRequestDedupKey parses a raw key string and extracts the userID and requestID
// from the request key.
func ParseRequestDedupKey(key string) (userID identity.Identity, requestID string, err error) {
	sections, err := parseRedisKey(key, requestDedupKeyPrefix, 2)
	if err != nil {
		err = errors.Annotate(err, "parsing RequestDedupKey").Err()
		return
	}
	userID, err = identity.MakeIdentity(sections[0])
	if err != nil {
		err = errors.Annotate(err, "parsing RequestDedupKey: userID").Err()
		return
	}
	requestID = sections[1]
	return
}

// RequestDedupKey returns the full redis key for a request dedup entry.
//
// Args:
//   - userID is the luci auth identity of the requestor.
//   - requestID is the user's provided requestID.
//
// Example (`RequestDedupKey("user:user@example.com", "something")`):
//
//   "a~r~user:user@example.com~something
//
// Returns a request deduplication key.
//
// None of the arguments may contain "~".
func RequestDedupKey(userID identity.Identity, requestID string) string {
	bld := strings.Builder{}
	bld.WriteString(requestDedupKeyPrefix)
	bld.WriteString(string(userID))
	bld.WriteString(QuotaFieldDelim)
	bld.WriteString(requestID)
	return bld.String()
}
