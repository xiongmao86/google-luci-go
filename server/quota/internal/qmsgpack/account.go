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
	"go.chromium.org/luci/server/quota/internal/quotakeys"
	"go.chromium.org/luci/server/quota/quotapb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var curAccountVersion = uint64(0)

// Account represents the packed account entry in redis.
type Account struct {
	Value       int64
	LastUpdated uint64
	LastRefill  uint64
	// Note that PolicyKey is the entire redis policy key.
	PolicyKey  string
	PolicyName string
}

// FromProto clears this Account and populates it from the given protobuf
// equivalent.
//
// As a convenience, returns `a`.
func (a *Account) FromProto(pb *quotapb.Account) *Account {
	a.Value = pb.Value
	a.LastRefill = uint64(pb.LastRefill.Seconds)
	a.LastUpdated = uint64(pb.LastUpdated.Seconds)
	if pb.LastPolicy != nil {
		a.PolicyKey = quotakeys.PolicyConfigKey(pb.LastPolicy.Namespace, pb.LastPolicy.Version)
		a.PolicyName = pb.LastPolicy.Name
	} else {
		a.PolicyKey = ""
		a.PolicyName = ""
	}
	return a
}

// ToProto returns a protobuf equivalent to this Account.
func (a *Account) ToProto() (*quotapb.Account, error) {
	ret := &quotapb.Account{
		Value:       a.Value,
		LastUpdated: &timestamppb.Timestamp{Seconds: int64(a.LastUpdated)},
		LastRefill:  &timestamppb.Timestamp{Seconds: int64(a.LastRefill)},
	}
	if a.PolicyKey != "" {
		polKey, err := quotakeys.ParseRedisKey(a.PolicyKey, quotakeys.PolicyConfigKind)
		if err != nil {
			return nil, err
		}
		ret.LastPolicy = &quotapb.PolicyID{
			Namespace: polKey[0],
			Version:   polKey[1],
			Name:      a.PolicyName,
		}
	}
	return ret, nil
}

// ToMsgpack encodes `a` as a msgpack prefixed with a version number.
//
// Panics on error (msgpack encoders are all generated code, so these errors
// would be impossible/unrecoverable anyway).
//
// The message is versioned by encoding a msgpack'd Integer, followed by the
// actual PolicyConfig message. Currently the only version supported is `0`.
func (a *Account) ToMsgpack() []byte {
	return encode(curAccountVersion, a)
}

// FromMpack clears `a` and then decodes `b` into this struct.
//
// Returns an error if `b` doesn't have the expected encoding.
//
// The message is versioned by encoding a msgpack'd Integer, followed by the
// actual Account message. Currently the only version supported is `0`.
//
// As a convenience, returns `a`.
func (a *Account) FromMpack(b []byte) (*Account, error) {
	return a, decodeVersion(b, func(dec *msgpack.Decoder, version uint64) (err error) {
		switch version {
		case 0:
			return dec.Decode(a)
		}
		return errors.Reason("unrecognized Account version: %d", version).Err()
	})
}
