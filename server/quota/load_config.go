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
	"crypto/sha256"
	"encoding/ascii85"
	"fmt"
	"strings"

	"github.com/gomodule/redigo/redis"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/quota/internal/qmsgpack"
	"go.chromium.org/luci/server/quota/internal/quotakeys"
	"go.chromium.org/luci/server/quota/quotapb"
)

// configHasher is an implementation for creating a content-addressed hash from
// a quotapb.Config.
type configHasher func(cfg *qmsgpack.PolicyConfig) string

// This uses our internal qmsgpack library to serialize the PolicyConfig and
// then hash it with sha256.
//
// I know that msgpack isn't, technically, deterministic, but we only need
// consistency from version to version in Go, and because we have unit-tests
// which will squak if the output format changes (see qmsgpack) I feel better
// about using this than inventing a custom serialization just for this hash.
// Note that protobuf is also, unfortunately, unsuitable for this purpose, as it
// is documented to not have a stable output (and the go implementation
// intentionally randomizes output in many cases), and we have less control over
// the protobuf libraries than we do over the msgpack output. Even the protobuf
// option for 'deterministic serialization' only covers serializations from the
// same BINARY; There's no guarantee that a future proto library version won't
// change the serialization.
//
// This generated text is hashed with sha256 and then encoded with ascii85 to
// produce a string which looks like:
//
//   $0|mo+]^aHaN<Jl6//WO=sVWaccSe^oYp[q.sdL,JjE
func configHashV1(cfg *qmsgpack.PolicyConfig) string {
	sha := sha256.New()
	if _, err := sha.Write(cfg.ToMsgpack()); err != nil {
		panic(err) // can't fail
	}
	sum := sha.Sum(nil)
	buf := make([]byte, ascii85.MaxEncodedLen(len(sum)))
	return fmt.Sprintf("$0|%s", string(buf[:ascii85.Encode(buf, sum)]))
}

var configHashMapping = map[quotapb.PolicyConfigHashVersion]configHasher{
	quotapb.PolicyConfigHashVersion_V1: configHashV1,
}

// LoadPoliciesManual ensures that version `version` of the given policy config is
// loaded for the given Application in `realm`.
//
// If a version of the policy config already exists for this namespace+version
// pair, this returns immediately without checking its content.
//
// Version must not contain "$" or "~".
//
// It is the application's responsibility to ensure that (namespace, version)
// always refers to the same `cfg` contents.
func (a Application) LoadPoliciesManual(ctx context.Context, realm string, version string, cfg *quotapb.PolicyConfig) error {
	_, err := a.loadPolicies(ctx, realm, &quotapb.PolicyConfigVersion{VersionType: &quotapb.PolicyConfigVersion_Version{
		Version: version,
	}}, cfg)
	return err
}

// LoadPoliciesAuto ensures that the given policy config is ingested with
// a content-hash version for the given Application in `realm`.
//
// If a version of the policy config already exists for this Application, realm,
// version, this returns immediately without checking its content.
//
// Returns the calculated version hash.
func (a Application) LoadPoliciesAuto(ctx context.Context, realm string, cfg *quotapb.PolicyConfig) (fullVersion string, err error) {
	return a.loadPolicies(ctx, realm, &quotapb.PolicyConfigVersion{VersionType: &quotapb.PolicyConfigVersion_HashVersion{
		HashVersion: quotapb.PolicyConfigHashVersion_V1,
	}}, cfg)
}

// loadPolicies ensures that version `version` of the given policy config is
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
// Returns the version string suitable for PolicyID and an error. If
// req.VersionType is `Version` then this is the same value and can be ignored.
func (a Application) loadPolicies(ctx context.Context, realm string, vers *quotapb.PolicyConfigVersion, cfg *quotapb.PolicyConfig) (fullVersion string, err error) {
	if a.id == "" {
		return "", errors.New("invalid application")
	}

	if err = vers.Validate(); err != nil {
		err = errors.Annotate(err, "quota.LoadPolicies").Err()
		return
	}

	// NOTE: this sorts the keys in PolicyConfig when ingesting it.
	packPolicy := (&qmsgpack.PolicyConfig{}).FromProto(cfg)

	switch x := vers.VersionType.(type) {
	case *quotapb.PolicyConfigVersion_HashVersion:
		// let configHashMapping lookup panic; Validate already checked that
		// x.HashVersion is a defined value.
		fullVersion = configHashMapping[x.HashVersion](packPolicy)

	case *quotapb.PolicyConfigVersion_Version:
		if strings.ContainsAny(x.Version, "~$") {
			return "", errors.Reason("manual version cannot contain ~ or $: %q", x.Version).Err()
		}
		fullVersion = x.Version

	default:
		panic("impossible: Validate() should have caught this")
	}

	conn, err := getRedisConn(ctx)
	if err != nil {
		return
	}
	defer func() {
		if err := conn.Close(); err != nil {
			logging.Errorf(ctx, "quota.LoadPolicies: unable to close redis connection: %s", err)
		}
	}()

	// If this thing exists, we're done.
	key := quotakeys.PolicyConfigKey(&quotapb.PolicyID{
		AppId:   a.id,
		Realm:   realm,
		Version: fullVersion,
	})
	exists, err := redis.Bool(conn.Do("EXISTS", key))
	if err != nil {
		err = errors.Annotate(err, "quota.LoadPolicies: unable to check existance of %q", key).Err()
		return
	}
	if exists {
		return
	}

	// At this point we'll call HSET; If we're racing, it's OK because the
	// application has ensured us that (namespace, fullVersion) always maps to the
	// same Config.
	args := make([]interface{}, 1+2+(len(cfg.Policies)*2))
	args[0] = key
	args[1] = "~loaded_secs"
	args[2] = clock.Now(ctx).Unix()
	for i, key := range packPolicy.PolicyNames {
		args[(i*2)+3] = key
		args[(i*2)+4] = packPolicy.Policies[i].ToMsgpack()
	}
	_, err = conn.Do("HSET", args...)
	err = errors.Annotate(err, "quota.LoadPolicies: unable to load config").Err()
	return
}
