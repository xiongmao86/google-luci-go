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
	"bytes"

	"github.com/vmihailenco/msgpack/v5"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/quota/internal/quotakeys"
	"go.chromium.org/luci/server/quota/quotapb"
)

// NOTE: the operator encodings only have to match the exact same version of the
// current lua script(s). These are not persisted to Redis and so don't need to
// have nearly the same robustness re: versioning.

type opTag int

const (
	updateOpTag opTag = iota
	resetOpTag
	setOpTag
)

type policyRef struct {
	KEYSIdx        int
	PolicyNamesIdx int
}

type opWrapper struct {
	Tag opTag
	Op  interface{}
}

type updateOp struct {
	AccountKeyIdx int
	PolicyRef     policyRef

	Delta              int64
	IgnorePolicyBounds bool
}

type resetOp struct {
	AccountKeyIdx int
	PolicyRef     policyRef

	Mode quotapb.ResetOp_Mode
}

type setOp struct {
	AccountKeyIdx int
	PolicyRef     policyRef

	Value              int64
	IgnorePolicyBounds bool
}

type scriptArg struct {
	// Number of seconds that the requestID will be remembered for.
	//
	// If 0 then there is no requestID.
	RequestIDExpirationSecs int

	// List of policy names.
	PolicyNames []string

	// The full list of ops to work on.
	Ops []opWrapper
}

type oneBasedStringIndex struct {
	values []string
	index  map[string]int
}

func (o *oneBasedStringIndex) intern(value string) int {
	idx, ok := o.index[value]
	if ok {
		return idx
	}
	o.values = append(o.values, value)

	idx = len(o.values)
	if o.index == nil {
		o.index = map[string]int{}
	}
	o.index[value] = idx
	return idx
}

// CreateScriptArg will generate the arguments to successfully EVAL the
// update-accounts.lua script.
func CreateScriptArg(knownAppsTypes map[string]stringset.Set, requestID string, ops []quotapb.Op) (keys []string, encoded string, err error) {
	// policyAccountKeys is a mixture of policyConfig and account redis keys.
	// operators will get indexes into this and then can pull the string directly
	// out of KEYS without any additionaly math.
	var policyAccountKeys oneBasedStringIndex

	// policyNames will be used to intern all the policy names in our scriptArg.
	var policyNames oneBasedStringIndex

	type getAccountPolicyer interface {
		GetAccount() *quotapb.AccountID
		GetPolicy() *quotapb.PolicyID
	}

	internAccountPolicy := func(o getAccountPolicyer, policyOptional bool) (account int, policy policyRef, err error) {
		aid, pid := o.GetAccount(), o.GetPolicy()

		resources, ok := knownAppsTypes[aid.AppId]
		if !ok {
			err = errors.Reason("unknown appId: %q", aid.AppId).Err()
			return
		}
		if pid != nil {
			if pid.AppId != aid.AppId {
				err = errors.Reason("account and policy in the same operation must have matching appIds: %q vr %q", aid.AppId, pid.AppId).Err()
				return
			}
		} else if !policyOptional {
			err = errors.New("policy is required")
			return
		}
		if !resources.Has(aid.ResourceType) {
			err = errors.Reason("unknown resource_type %q for application %q", aid.ResourceType, aid.AppId).Err()
			return
		}

		account = policyAccountKeys.intern(quotakeys.AccountKey(aid))

		if pid != nil {
			policy = policyRef{
				KEYSIdx:        policyAccountKeys.intern(quotakeys.PolicyConfigKey(pid)),
				PolicyNamesIdx: policyNames.intern(pid.Name),
			}
		}

		return
	}

	arg := scriptArg{}
	if requestID != "" {
		arg.RequestIDExpirationSecs = 3600
	}

	for _, op := range ops {
		switch x := op.(type) {
		case *quotapb.UpdateOp:
			account, policy, err := internAccountPolicy(x, false)
			if err != nil {
				return nil, "", err
			}
			arg.Ops = append(arg.Ops, opWrapper{
				updateOpTag,
				&updateOp{
					AccountKeyIdx:      account,
					PolicyRef:          policy,
					Delta:              x.Delta,
					IgnorePolicyBounds: x.IgnorePolicyBounds,
				},
			})

		case *quotapb.ResetOp:
			account, policy, err := internAccountPolicy(x, false)
			if err != nil {
				return nil, "", err
			}
			arg.Ops = append(arg.Ops, opWrapper{
				resetOpTag,
				&resetOp{
					AccountKeyIdx: account,
					PolicyRef:     policy,
					Mode:          x.Mode,
				},
			})

		case *quotapb.SetOp:
			account, policy, err := internAccountPolicy(x, true)
			if err != nil {
				return nil, "", err
			}
			arg.Ops = append(arg.Ops, opWrapper{setOpTag,
				&setOp{
					AccountKeyIdx:      account,
					PolicyRef:          policy,
					Value:              x.Value,
					IgnorePolicyBounds: x.IgnorePolicyBounds,
				},
			})
		default:
			panic("impossible: unknown quotapb.Op")
		}
	}

	arg.PolicyNames = policyNames.values
	// lua doesn't like nil
	if arg.PolicyNames == nil {
		arg.PolicyNames = []string{}
	}
	if arg.Ops == nil {
		arg.Ops = []opWrapper{}
	}

	enc := msgpack.GetEncoder()
	defer msgpack.PutEncoder(enc)
	buf := bytes.Buffer{}
	enc.Reset(&buf)
	enc.UseCompactInts(true)
	enc.UseArrayEncodedStructs(true)
	if err := enc.Encode(arg); err != nil {
		panic(err) // bytes.Buffer doesn't err
	}
	return policyAccountKeys.values, buf.String(), nil
}
