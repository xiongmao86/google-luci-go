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
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/ascii85"
	"fmt"
	"sort"
	"strings"

	"github.com/gomodule/redigo/redis"
	"github.com/vmihailenco/msgpack"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/quota/quotapb"
)

// ConfigHasher is an implementation for creating a content-addressed hash from
// a quotapb.Config.
//
//
type ConfigHasher interface {
	computeHash(keys []string, cfg *quotapb.Config) string
}

type configHashV1 struct{}

func (configHashV1) computeHash(keys []string, cfg *quotapb.Config) string {
	sha := sha256.New()
	for _, key := range keys {
		pol := cfg.Policy[key]
		if _, err := fmt.Fprintf(sha, "n=%q|d=%d|l=%d|r=%d\n", pol.Name, pol.Default, pol.Limit, pol.Replenishment); err != nil {
			panic(errors.Annotate(err, "sha256.Write").Err()) // impossible; sha256.Write doesn't return errors.
		}
	}
	sum := sha.Sum(nil)
	buf := make([]byte, ascii85.MaxEncodedLen(len(sum)))
	return fmt.Sprintf("%s:%s", ConfigHashVersion1, string(buf[:ascii85.Encode(buf, sum)]))
}

// These are the valid `version` values which will produce a valid config hash
// from LoadPolicies.
const (
	// ConfigHashVersion1 is computed as "$1:<sha256|ascii85>".
	ConfigHashVersion1 = "$1"
)

var supportedConfigHashVersions = map[string]ConfigHasher{
	ConfigHashVersion1: configHashV1{},
}

// LoadPolicies ensures that version `version` of the given policy config is
// loaded into the given `namespace`.
//
// If a version of the policy config already exists for this namespace+version
// pair, this returns immediately without checking its content.
//
// Version must not contain "/".
//
// It is the application's responsibility to ensure that (namespace, version)
// always refers to the same `cfg` contents.
//
// You may pass one of the ConfigHashVersionXXX constants from this package as
// `version`. If you do, LoadPolicies will generate a deterministic content hash
// of `cfg` and return that as `fullVersion`. It is otherwise invalid to pass
// a `version` string starting with "$".
//
// Sorts `cfg.Policy` as a side-effect.
//
// Returns the version string suitable for PolicyRef and an error. If `version`
// was not in supportedConfigHashVersions, `fullVersion` is the same as the
// provided `version` string and can be ignored.
func LoadPolicies(ctx context.Context, version string, cfg *quotapb.Config) (fullVersion string, err error) {
	keys := make([]string, 0, len(cfg.Policy))
	for k := range cfg.Policy {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	if strings.HasPrefix(version, "$") {
		hasher, ok := supportedConfigHashVersions[version]
		if !ok {
			err = errors.Reason("quota.LoadPolicies: invalid hash version %q", version).Err()
			return
		}
		fullVersion = hasher.computeHash(keys, cfg)
	} else {
		fullVersion = version
	}

	conn, keyPrefix, err := getRedisConn(ctx)
	if err != nil {
		return
	}

	defer func() {
		if err := conn.Close(); err != nil {
			logging.Errorf(ctx, "quota.LoadPolicies: unable to close redis connection: %s", err)
		}
	}()

	// If this thing exists, we're done.
	key := fmt.Sprintf("%s%s/%s:%s", keyPrefix, policyKeyPrefix, namespace, fullVersion)
	exists, err := redis.Bool(conn.Do("EXISTS", key))
	if err != nil {
		return errors.Annotate(err, "quota.LoadPolicies: unable to check existance of %s:%s", namespace, fullVersion).Err()
	}
	if exists {
		return nil
	}

	// At this point we'll call HSET; If we're racing, it's OK because the
	// application has ensured us that (namespace, fullVersion) always maps to the
	// same Config.

	names := stringset.New(len(cfg.Policy))
	for _, pol := range cfg.Policy {
		if names.Has(pol.Name) {
			return errors.Reason("quota.LoadPolicies: duplicate name %q", pol.Name).Err()
		}
	}
	// TODO(iannucci): other validation?

	var buf bytes.Buffer
	enc := msgpack.NewEncoder(&buf)

	args := make([]interface{}, 1+2+(len(cfg.Policy)*2))
	args[0] = key
	args[1] = "$loaded"
	args[2] = clock.Now(ctx).Unix()
	for i, pol := range cfg.Policy {
		buf.Reset()
		if err := enc.Encode([]int64{pol.Default, pol.Limit, pol.ReplenishmentThousandths}); err != nil {
			panic(err) // can only happen if buf.Write fails... which it can't
		}
		args[i+3] = pol.Name
		args[i+4] = buf.Bytes()
	}

	_, err = conn.Do("HSET", args...)
	return errors.Annotate(err, "quota.LoadPolicies: unable to load config").Err()
}
