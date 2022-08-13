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
	"strings"

	"github.com/vmihailenco/msgpack"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/quota/quotapb"
)

// Current version that a Policy record will be encoded with.
//
// The envelope encoding is:
//
//   [version, <version_specific>]
//
// The current full encoding would be:
//
//   [0, [Default, Limit, Replenish]]
//
// Note that the envelope has 2 bytes of overhead (x92x00)
// and would only grow to 3 bytes at version 128.
//
// Note also that lua/policy.lua.fragment needs to be kept in sync with format
// changes here.
const currentPolicyMsgpackVersion = 0

func policyPBToMsgpack(p *quotapb.Policy) (string, error) {
	buf := bytes.Buffer{}
	enc := msgpack.NewEncoder(&buf)
	err := enc.Encode([]interface{}{
		uint64(currentPolicyMsgpackVersion),
		[]interface{}{
			p.Default,
			p.Limit,
			p.Replenish,
		},
	})
	return buf.String(), err
}

func policyMsgpackToPb(p string) (*quotapb.Policy, error) {
	ret := &quotapb.Policy{}
	dec := msgpack.NewDecoder(strings.NewReader(p))

	envelopeSize, err := dec.DecodeArrayLen()
	if err != nil {
		return nil, err
	}
	if envelopeSize != 2 {
		return nil, errors.Reason("unexpected envelope size %d != 2", envelopeSize).Err()
	}

	vers, err := dec.DecodeUint()
	if err != nil {
		return nil, err
	}

	switch vers {
	case 0:
		arrSize, err := dec.DecodeArrayLen()
		if arrSize != 3 {
			return nil, errors.Reason("unexpected array size %d != 3", arrSize).Err()
		}

		ret.Default, err = dec.DecodeUint64()
		if err != nil {
			return nil, err
		}
		ret.Limit, err = dec.DecodeUint64()
		if err != nil {
			return nil, err
		}
		ret.Replenish, err = dec.DecodeInt64()
		if err != nil {
			return nil, err
		}

	default:
		return nil, errors.Reason("unsupported Policy version %d", vers).Err()
	}
	return ret, nil
}
