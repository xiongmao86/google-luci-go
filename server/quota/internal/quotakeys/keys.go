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
	"encoding/ascii85"
	"strings"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/quota/quotapb"
)

// We pick these delimiters because ascii85 doesn't use them, but they're still
// printable.
const (
	// This is used to delimit sections of keys which are user provided values.
	quotaKeyFieldDelim = "~"

	// This is used to delimit sections within the user provided values.
	userKeyFieldDelim = "|"
)

var errMalformedKey = errors.New("provided key is not a quota redis key")

// RedisKeyPrefix is the prefixe used used by ALL Redis keys in this module.
//
// It'll be repeated many times in the db, so we picked `"a` (i.e quota-ah)...
// Unique? Short? Cute? Obscure? Yes.
const RedisKeyPrefix = `"a`

// Kind indicates the "kind" of key that we're dealing with. This is a 1-letter
// code which is cooked into the redis key after the RedisKeyPrefix.
type Kind string

// These are the valid kinds of keys used by the quota library.
const (
	PolicyConfigKind Kind = "p"
	AccountKind      Kind = "a"
	RequestDedupKind Kind = "r"
)

// ReservedCharacters is the set of characters which are reserved within
// Application-specific-identifiers (ASIs)
const ReservedCharacters = quotaKeyFieldDelim + userKeyFieldDelim

// ParseRedisKey will parse a quota library redis key, and return all the
// sections, stripping the RedisKeyPrefix if present.
func ParseRedisKey(key string, kind Kind) ([]string, error) {
	ret := strings.Split(key, "~")
	if ret[0] != RedisKeyPrefix {
		return nil, errors.Annotate(errMalformedKey, "missing prefix").Err()
	}
	if ret[1] != string(kind) {
		return nil, errors.Annotate(errMalformedKey, "wrong kind (%q, expected %q)", ret[1], kind).Err()
	}
	return ret[2:], nil
}

// PolicyConfigKey returns the full redis key for a policy.
//
// Example:
//
//  PolicyConfigKey(&PolicyID{
//    AppId: "cv",
//    Realm: "chromium:@root",
//    Version: "$1:dead...beef",
//  }) == "a~p~cv~chromium:@root~$1:dead...beef
//
// Returns a policy key.
//
// `id` must already be validated.
func PolicyConfigKey(id *quotapb.PolicyID) string {
	return strings.Join([]string{RedisKeyPrefix, string(PolicyConfigKind), id.AppId, id.Realm, id.Version}, quotaKeyFieldDelim)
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
	return strings.Join([]string{RedisKeyPrefix, string(AccountKind), id.AppId, id.Realm, id.ResourceType, id.Namespace, id.Name}, quotaKeyFieldDelim)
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
	return strings.Join([]string{RedisKeyPrefix, string(RequestDedupKind), string(userID), requestID}, quotaKeyFieldDelim)
}

func extendBuffer(buf []byte, n int) []byte {
	if cap(buf)-len(buf) < n {
		buf = append(make([]byte, 0, len(buf)+n), buf...)
	}
	return buf
}

// AssembleASI will return an ASI with the given sections.
//
// Sections are assembled with a "|" separator verbatim, unless the section
// contains a "|", "~" or begins with "{". In this case the section will be
// encoded with ascii85 and inserted to the final string with a "{" prefix
// character.
func AssembleASI(sections ...string) string {
	encodedSections := make([]string, len(sections))
	var buf []byte

	for i, section := range sections {
		if strings.ContainsAny(section, ReservedCharacters) || strings.HasPrefix(section, "{") {
			buf = extendBuffer(buf, ascii85.MaxEncodedLen(len(section))+1)
			buf[0] = '{'
			smallBuf := buf[1:]
			sections[i] = string(buf[:ascii85.Encode(smallBuf, []byte(section))+1])
		} else {
			sections[i] = section
		}
	}
	return strings.Join(encodedSections, "|")
}

// DecodeASI will return the sections within an ASI, decoding any which appear
// to be ascii85-encoded.
//
// If a section has the ascii85 prefix, but doesn't correctly decode, it's
// returned verbatim.
func DecodeASI(asi string) []string {
	var buf []byte
	sections := strings.Split(asi, "|")
	for i, section := range sections {
		if strings.HasPrefix(section, "{") {
			buf = extendBuffer(buf, len(section)-1)
			ndst, _, err := ascii85.Decode(buf, []byte(section[1:]), true)
			if err == nil {
				sections[i] = string(buf[:ndst])
			}
		}
	}
	return sections
}
