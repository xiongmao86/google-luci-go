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

package qmsgpack

import (
	"sort"

	"github.com/vmihailenco/msgpack/v5"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/quota/quotapb"
)

var curPolicyConfigVersion = uint64(0)

// PolicyConfig represents the packed policy configuration.
//
// Currently this is ONLY used for hashing purposes.
type PolicyConfig struct {
	Namespace string

	// PolicyNames MUST ALWAYS the sorted set of policy names and corresponds 1:1
	// with Policies.
	PolicyNames []string
	Policies    []*Policy
}

// FromProto clears this PolicyConfig and populates it from the given protobuf
// equivalent.
//
// As a convenience, returns `cfg`.
func (cfg *PolicyConfig) FromProto(pb *quotapb.PolicyConfig) *PolicyConfig {
	cfg.Namespace = pb.Namespace
	if len(pb.Policies) > 0 {
		cfg.PolicyNames = make([]string, 0, len(pb.Policies))
		cfg.Policies = make([]*Policy, len(pb.Policies))
		for name := range pb.Policies {
			cfg.PolicyNames = append(cfg.PolicyNames, name)
		}
		sort.Strings(cfg.PolicyNames)
		for i, name := range cfg.PolicyNames {
			pol := &Policy{}
			pol.FromProto(pb.Policies[name])
			cfg.Policies[i] = pol
		}
	} else {
		cfg.PolicyNames = nil
		cfg.Policies = nil
	}
	return cfg
}

// ToProto returns a protobuf equivalent to this PolicyConfig.
func (cfg *PolicyConfig) ToProto() *quotapb.PolicyConfig {
	ret := &quotapb.PolicyConfig{}
	ret.Namespace = cfg.Namespace
	if len(cfg.Policies) > 0 {
		ret.Policies = make(map[string]*quotapb.Policy, len(cfg.Policies))
		for i, name := range cfg.PolicyNames {
			ret.Policies[name] = cfg.Policies[i].ToProto()
		}
	}
	return ret
}

// ToMsgpack encodes `cfg` as a msgpack prefixed with a version number.
//
// Panics on error (msgpack encoders are all generated code, so these errors
// would be impossible/unrecoverable anyway).
//
// The message is versioned by encoding a msgpack'd Integer, followed by the
// actual PolicyConfig message. Currently the only version supported is `0`.
func (cfg *PolicyConfig) ToMsgpack() []byte {
	return encode(curPolicyConfigVersion, cfg)
}

// FromMpack clears `cfg` and then decodes `b` into this struct.
//
// Returns an error if `b` doesn't have the expected encoding.
//
// The message is versioned by encoding a msgpack'd Integer, followed by the
// actual PolicyConfig message. Currently the only version supported is `0`.
//
// As a convenience, returns `cfg`.
func (cfg *PolicyConfig) FromMpack(b []byte) (*PolicyConfig, error) {
	return cfg, decodeVersion(b, func(dec *msgpack.Decoder, version uint64) (err error) {
		switch version {
		case 0:
			return dec.Decode(cfg)
		}
		return errors.Reason("unrecognized PolicyConfig version: %d", version).Err()
	})
}
