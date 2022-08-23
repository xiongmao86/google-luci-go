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
	"github.com/vmihailenco/msgpack/v5"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/quota/quotapb"
)

var curPolicyVersion = uint64(0)

// Policy represents the packed policy entry in redis.
type Policy struct {
	Default uint64
	Limit   uint64

	// optional, but lua has issues with nil, so no pointer here
	Refill PolicyRefill

	LifetimeSecs uint64
}

// PolicyRefill represents the packed policy refill sub-entry of `Policy` in
// redis.
type PolicyRefill struct {
	Units     int64
	EverySecs uint32
}

// FromProto clears this Policy and populates it from the given protobuf
// equivalent.
//
// As a convenience, returns `p`.
func (p *Policy) FromProto(pb *quotapb.Policy) *Policy {
	p.Default = pb.Default
	p.Limit = pb.Limit
	if pb.Refill != nil {
		p.Refill.Units = pb.Refill.Units
		p.Refill.EverySecs = pb.Refill.EverySecs
	} else {
		p.Refill = PolicyRefill{}
	}
	p.LifetimeSecs = pb.LifetimeSecs
	return p
}

// ToProto returns a protobuf equivalent to this Policy.
func (p *Policy) ToProto() *quotapb.Policy {
	ret := &quotapb.Policy{
		Default: p.Default,
		Limit:   p.Limit,
	}
	if p.Refill.Units != 0 {
		ret.Refill = &quotapb.Policy_Refill{
			Units:     p.Refill.Units,
			EverySecs: p.Refill.EverySecs,
		}
	}
	ret.LifetimeSecs = p.LifetimeSecs
	return ret
}

// FromMpack clears `p` and then decodes `b` into this struct.
//
// Returns an error if `b` doesn't have the expected encoding.
//
// The message is versioned by encoding a msgpack'd Integer, followed by the
// actual Policy message. Currently the only version supported is `0`.
//
// As a convenience, returns `p`.
func (p *Policy) FromMpack(b []byte) (*Policy, error) {
	return p, decodeVersion(b, func(dec *msgpack.Decoder, version uint64) (err error) {
		switch version {
		case 0:
			return dec.Decode(p)
		}
		return errors.Reason("unrecognized Policy version: %d", version).Err()
	})
}

// ToMsgpack encodes `pol` as a msgpack prefixed with a version number.
//
// Panics on error (msgpack encoders are all generated code, so these errors
// would be impossible/unrecoverable anyway).
//
// The message is versioned by encoding a msgpack'd Integer, followed by the
// actual Policy message. Currently the only version supported is `0`.
func (p *Policy) ToMsgpack() []byte {
	return encode(curPolicyVersion, p)
}
