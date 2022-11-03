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

const accountKeyPrefix = redisKeyPrefix + QuotaFieldDelim + "a" + QuotaFieldDelim

// ParseAccountKey parses a raw key string and extracts a AccountID
// from it (or returns an error).
func ParseAccountKey(key string) (*quotapb.AccountID, error) {
	sections, err := parseRedisKey(key, accountKeyPrefix, 5)
	if err != nil {
		return nil, errors.Annotate(err, "parsing AccountID").Err()
	}
	return &quotapb.AccountID{
		AppId:        sections[0],
		Realm:        sections[1],
		Namespace:    sections[2],
		Name:         sections[3],
		ResourceType: sections[4],
	}, nil
}

// AccountKey returns the full redis key for an account.
//
// Example:
//   AccountKey(AccountID{
//     AppId: "cv",
//     Realm: "chrome:someRealm",
//     ResourceType: "runs",
//     Namespace: "groupname",
//     Name: "something",
//   }) == "a~a~cv~chrome:someRealm~runs~groupname~something
//
// Returns an account key.
//
// `id` must already be validated.
func AccountKey(id *quotapb.AccountID) string {
	bld := strings.Builder{}
	bld.WriteString(accountKeyPrefix)
	bld.WriteString(id.AppId)
	bld.WriteString(QuotaFieldDelim)
	bld.WriteString(id.Realm)
	bld.WriteString(QuotaFieldDelim)
	bld.WriteString(id.Namespace)
	bld.WriteString(QuotaFieldDelim)
	bld.WriteString(id.Name)
	bld.WriteString(QuotaFieldDelim)
	bld.WriteString(id.ResourceType)
	return bld.String()
}
