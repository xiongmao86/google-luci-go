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
	"crypto/sha256"
	"io"
	"strings"
)

// We pick these delimiters because ascii85 doesn't use them, but they're still
// printable.
const (
	// This is used to delimit sections of keys which are user provided values.
	quotaKeyFieldDelim = "~"

	// This is used to delimit sections within the user provided values.
	userKeyFieldDelim = "|"
)

// RedisKeyPrefix is the prefixe used used by ALL Redis keys in this module.
//
// It'll be repeated many times in the db, so we picked `"a` (i.e quota-ah)...
// Unique? Short? Cute? Obscure? Yes.
const RedisKeyPrefix = `"a`

// PolicyKeyPrefix is the

const reservedCharacters = quotaKeyFieldDelim + userKeyFieldDelim

// policyConfigKey returns the full redis key for a policy.
//
// Args:
//   - namespace is the user-provided "app|scope" namespace for the PolicyConfig
//   - version is the configHash OR user-provided version of the policy.
//
// Example (`policyConfigKey("cv|chromium", "$1:dead...beef"`)):
//   "a~p~cv|chromium~$1:dead...beef
//
// Returns a policy key.
//
// All arguments must already be validated (i.e. namespace has 2 segments,
// version has none, and neither contain quotaKeyFieldDelim)
func policyConfigKey(namespace, version string) string {
	return strings.Join([]string{RedisKeyPrefix, "p", namespace, version}, quotaKeyFieldDelim)
}

// accountKey returns the full redis key for an account.
//
// Args:
//   name - See quotapb.AccountID.name
//
// Example (`accountKey("cv|chrome|groupname|max_runs|user@example.com")`):
//
//   "a~a~cv|chrome|groupname|max_runs|user@example.com
//
// Returns an accountKey.
//
// All arguments must already be validated (i.e. name has 5 segments, doesn't
// contain quotaKeyFieldDelim)
func accountKey(name string) string {
	return strings.Join([]string{RedisKeyPrefix, "a", name}, quotaKeyFieldDelim)
}

// requestDedupKey returns the full redis key for a request dedup entry.
//
// Args:
//   - userID is the luci auth identity of the requestor.
//   - requestID is the user's provided requestID.
//
// Example (`requestDedupKey("user:user@example.com", "something")`):
//
//   "a~r~user:user@example.com~something
//
// Returns an accountKey.
//
// All arguments must already be validated (i.e. userID and requestID have
// 0 segments, and neither contains quotaKeyFieldDelim)
func requestDedupKey(userID, requestID string) string {
	return strings.Join([]string{RedisKeyPrefix, "r", userID, requestID}, quotaKeyFieldDelim)
}
