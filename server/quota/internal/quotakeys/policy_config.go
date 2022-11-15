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

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/quota/quotapb"
)

// These are the valid kinds of key prefixes used by the quota library.
const (
	policyConfigPrefix = redisKeyPrefix + QuotaFieldDelim + "p" + QuotaFieldDelim
)

const (
	manualVersionPrefix = "#"
	hashV1VersionPrefix = "$1:"
)

// ParsePolicyConfigKey parses a raw key string and extracts a PolicyConfigID
// from it (or returns an error).
func ParsePolicyConfigKey(key string) (*quotapb.PolicyConfigID, error) {
	sections, err := parseRedisKey(key, policyConfigPrefix, 3)
	if err != nil {
		return nil, errors.Annotate(err, "parsing PolicyConfigID").Err()
	}
	ret := &quotapb.PolicyConfigID{
		AppId: sections[0],
		Realm: sections[1],
	}
	if strings.HasPrefix(sections[2], manualVersionPrefix) {
		ret.VersionKind = quotapb.PolicyConfigID_MANUAL
		ret.Version = sections[2][len(manualVersionPrefix):]
	} else if strings.HasPrefix(sections[2], hashV1VersionPrefix) {
		ret.VersionKind = quotapb.PolicyConfigID_HASH_V1
		ret.Version = sections[2][len(hashV1VersionPrefix):]
	} else {
		return nil, errors.New("parsing PolicyConfigID: unknown version prefix")
	}
	return ret, nil
}

// PolicyConfigKey returns the full redis key for a PolicyConfig.
//
// Example:
//
//  PolicyConfigKey(&PolicyID{
//    AppId: "cv",
//    Realm: "chromium:@root",
//    VersionKind: MANUAL,
//    Version: "dead...beef",
//  }) == "a~p~cv~chromium:@root~#dead...beef
//
// Returns a policy key.
//
// `id` must already be validated, or this could panic.
func PolicyConfigKey(id *quotapb.PolicyConfigID) string {
	bld := strings.Builder{}
	bld.WriteString(policyConfigPrefix)
	bld.WriteString(id.AppId)
	bld.WriteString(QuotaFieldDelim)
	bld.WriteString(id.Realm)
	bld.WriteString(QuotaFieldDelim)
	switch id.VersionKind {
	case quotapb.PolicyConfigID_MANUAL:
		bld.WriteString("#")
	case quotapb.PolicyConfigID_HASH_V1:
		bld.WriteString("$1:")
	default:
		panic("invalid PolicyID VersionKind")
	}
	bld.WriteString(id.Version)
	return bld.String()
}
