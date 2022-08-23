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
	"strings"

	"github.com/gomodule/redigo/redis"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/quota/internal/lua"
	"go.chromium.org/luci/server/quota/internal/qmsgpack"
	"go.chromium.org/luci/server/quota/internal/quotakeys"
	"go.chromium.org/luci/server/quota/quotapb"
	"go.chromium.org/luci/server/redisconn"
)

// ErrInsufficientQuota is returned by UpdateQuota when the updates were not
// applied due to insufficient quota.
var ErrInsufficientQuota = errors.New("insufficient quota")

// UpdateAccountsScript is a reference to the lua script used by the quota
// library. This is only a public symbol in order to patch it with
// the quotatestmonkeypatch library.
var UpdateAccountsScript = lua.UpdateAccountsScript

// Adjust combines several quota operations into one atomic action with a single
// requestID.
//
// Any AppId and ResourceType in `ops` must have already been registered.
//
// The requestID won't be consumed until this returns success, and once it's
// successful, it will continue to return success without any quota changes for
// 2 hours. The requestID is tied to auth.CurrentIdentity. If requestID is
// empty, this operation is not idempotent.
//
// Policies must already be loaded with LoadPolicies.
func Adjust(ctx context.Context, requestID string, ops ...quotapb.Op) error {
	conn, err := redisconn.Get(ctx)
	if err != nil {
		return errors.Annotate(err, "quota.Adjust: unable to get redisconn").Err()
	}
	defer func() {
		if err := conn.Close(); err != nil {
			logging.Errorf(ctx, "quota.Adjust: unable to close redis connection: %s", err)
		}
	}()

	keys, arg, err := qmsgpack.CreateScriptArg(getRegisteredAppsTypes(), requestID, ops)

	// KEYS
	//   Mix of policy and account keys interned into policyAccountKeys.
	//   The requestID key
	//
	// ARGV:
	//   encoded scriptArg
	numKeys := len(keys)
	if requestID != "" {
		numKeys++
	}
	fullArgs := make(redis.Args, 0, numKeys+2)
	fullArgs = fullArgs.Add(numKeys)
	fullArgs = fullArgs.AddFlat(keys)
	if requestID != "" {
		fullArgs = fullArgs.Add(quotakeys.RequestDedupKey(auth.CurrentIdentity(ctx), requestID))
	}
	fullArgs = fullArgs.Add(arg)

	resp, err := redis.String(UpdateAccountsScript.DoContext(ctx, conn, fullArgs...))
	if err != nil {
		return errors.Annotate(err, "quota.Adjust: running script").Err()
	}
	if strings.HasPrefix(resp, "OPERR") {
		// TODO: it should be possible to decode the rest of the response as msgpack
		// to return more detailed error information.
		return ErrInsufficientQuota
	} else if strings.HasPrefix(resp, "OK") {
		return nil
	} else {
		logging.Warningf(ctx, "got reply: %q", resp)
	}

	return err
}
