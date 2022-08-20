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

	"github.com/gomodule/redigo/redis"
	"github.com/vmihailenco/msgpack/v5"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/quota/internal/lua"
	"go.chromium.org/luci/server/quota/internal/quotakeys"
	"go.chromium.org/luci/server/quota/quotapb"
	"go.chromium.org/luci/server/redisconn"
)

// ErrInsufficientQuota is returned by UpdateQuota when the updates were not
// applied due to insufficient quota.
var ErrInsufficientQuota = errors.New("insufficient quota")

var updateAccountsScript = func() *redis.Script {
	asset := lua.GetAssetString("update-accounts.lua")
	if asset == "" {
		panic(errors.New("quota: unable to read update-accounts.lua"))
	}
	return redis.NewScript(-1, asset)
}()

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

// Adjust combines several quota operations into one atomic action with a single
// requestID.
//
// The requestID won't be consumed until this returns success, and once it's
// successful, it will continue to return success without any quota changes for
// 2 hours.
//
// Policies must already be loaded with LoadPolicies.
func Adjust(ctx context.Context, requestID string, ops ...quotapb.Op) error {
	conn, err := redisconn.Get(ctx)
	if err != nil {
		return errors.Annotate(err, "quota.Atomically: unable to get redisconn").Err()
	}
	defer func() {
		if err := conn.Close(); err != nil {
			logging.Errorf(ctx, "quota.Atomically: unable to close redis connection: %s", err)
		}
	}()

	// policyAccountKeys is a mixture of policyConfig and account redis keys.
	// operators will get indexes into this and then can pull the string directly
	// out of KEYS without any additionaly math.
	var policyAccountKeys oneBasedStringIndex

	// policyAccountNames will be used to intern all the policy names in our scriptArg.
	var policyAccountNames oneBasedStringIndex

	internPolicy := func(id *quotapb.PolicyID) *objRef {
		if id == nil {
			return nil
		}

		policyKey := quotakeys.PolicyConfigKey(id.Namespace, id.Version)
		return &objRef{
			KEYSIdx:  policyAccountKeys.intern(policyKey),
			NamesIdx: policyAccountNames.intern(id.Name),
		}
	}

	internAccount := func(account *quotapb.AccountID) *objRef {
		return &objRef{
			KEYSIdx:  policyAccountKeys.intern(quotakeys.AccountKey(account.Realm, account.Namespace)),
			NamesIdx: policyAccountNames.intern(account.Name),
		}
	}

	arg := scriptArg{
		RequestIDExpirationSecs: 3600, // TODO: make configurable
	}

	for _, op := range ops {
		switch x := op.(type) {
		case *quotapb.UpdateOp:
			arg.Ops = append(arg.Ops, opWrapper{
				updateOpTag,
				&updateOp{
					AccountRef: *internAccount(x.Account),
					PolicyRef:  *internPolicy(x.Policy),
					Delta:      x.Delta,
					OverflowOK: x.OverflowOk,
				},
			})
		case *quotapb.ResetOp:
			arg.Ops = append(arg.Ops, opWrapper{
				resetOpTag,
				&resetOp{
					AccountRef: *internAccount(x.Account),
					PolicyRef:  *internPolicy(x.Policy),
					Mode:       x.Mode,
				},
			})
		case *quotapb.SetOp:
			arg.Ops = append(arg.Ops, opWrapper{setOpTag,
				&setOp{
					AccountRef: *internAccount(x.Account),
					PolicyRef:  internPolicy(x.Policy),
					Value:      x.Value,
					OverflowOK: x.OverflowOk,
				},
			})
		default:
			panic("impossible: unknown quotapb.Op")
		}
	}

	arg.Names = policyAccountNames.values

	enc := msgpack.GetEncoder()
	defer msgpack.PutEncoder(enc)
	enc.UseArrayEncodedStructs(true)
	enc.UseCompactInts(true)

	buf := bytes.Buffer{}
	enc.Reset(&buf)
	if err := enc.Encode(arg); err != nil {
		panic(err) // bytes.Buffer doesn't err
	}

	// KEYS
	//   Mix of policy and account keys interned into policyAccountKeys.
	//   The requestID key
	//
	// ARGV:
	//   encoded scriptArg

	numKeys := len(policyAccountKeys.values) + 1
	fullArgs := make(redis.Args, 0, numKeys+2)
	fullArgs = fullArgs.Add(numKeys)
	fullArgs = fullArgs.AddFlat(policyAccountKeys.values)
	fullArgs = fullArgs.Add(quotakeys.RequestDedupKey(auth.CurrentIdentity(ctx), requestID))
	fullArgs = fullArgs.Add(buf.String())

	// TODO(iannucci): handle rsp
	_, err = lua.UpdateAccountsScript.DoContext(ctx, conn, fullArgs...)

	return err
}
