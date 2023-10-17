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

	"github.com/gomodule/redigo/redis"
	"github.com/vmihailenco/msgpack/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/proto/msgpackpb"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/quota/internal/quotakeys"
	"go.chromium.org/luci/server/quota/quotapb"
)

// allowGroup is a Chrome Infra Auth group, members of which are allowed to call admin API.
// TODO(crbug/1466346): Update allowGroup to be passed as a cmdline flag so that different services can use different
// allowGroups.
const allowGroup = "luci-server-quota-admins"

// Ensure quotaAdmin implements QuotaAdminServer at compile-time.
var _ quotapb.AdminServer = &quotaAdmin{}

// quotaAdmin implements quotapb.QuotaAdminServer.
type quotaAdmin struct{}

// checkAllowed validates if the current user is a part of the allowGroup.
func checkAllowed(ctx context.Context, name string) error {
	switch yes, err := auth.IsMember(ctx, allowGroup); {
	case err != nil:
		return errors.Annotate(err, "failed to check ACL").Err()
	case !yes:
		return appstatus.Errorf(codes.PermissionDenied, "not a member of %s", allowGroup)
	default:
		logging.Infof(ctx, "%s is calling admin.%s", auth.CurrentIdentity(ctx), name)
		return nil
	}
}

// GetAccounts returns the indicated Accounts.
func (q *quotaAdmin) GetAccounts(ctx context.Context, req *quotapb.GetAccountsRequest) (rsp *quotapb.GetAccountsResponse, err error) {
	defer func() { err = appstatus.GRPCifyAndLog(ctx, err) }()
	if err := checkAllowed(ctx, "GetAccounts"); err != nil {
		return nil, err
	}

	rsp = &quotapb.GetAccountsResponse{}
	if len(req.Account) == 0 {
		return rsp, nil
	}

	args := make(redis.Args, 0, len(req.Account))
	for _, accountID := range req.Account {
		args = append(args, quotakeys.AccountKey(accountID))

		// rsp contains an entry for all the requested accounts, in spite of their existence.
		rsp.Accounts = append(rsp.Accounts, &quotapb.GetAccountsResponse_AccountState{
			Id: accountID,
		})
	}

	err = withRedisConn(ctx, func(conn redis.Conn) error {
		accountsRaw, err := redis.Strings(conn.Do("MGET", args...))
		if err != nil {
			return errors.Annotate(err, "running MGET").Err()
		}

		for i, accountRaw := range accountsRaw {
			if accountRaw == "" {
				continue
			}

			account := &quotapb.Account{}
			if err := msgpackpb.Unmarshal(msgpack.RawMessage(accountRaw), account); err != nil {
				return err
			}

			rsp.Accounts[i].Account = account
			rsp.Accounts[i].ProjectedBalance = account.GetBalance()
		}

		return nil
	})

	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to query accounts: %s", err)
	}

	return rsp, nil
}

// ApplyOps applies the given Ops to the Quota state.
func (q *quotaAdmin) ApplyOps(ctx context.Context, req *quotapb.ApplyOpsRequest) (rsp *quotapb.ApplyOpsResponse, err error) {
	defer func() { err = appstatus.GRPCifyAndLog(ctx, err) }()
	if err = checkAllowed(ctx, "ApplyOps"); err != nil {
		return
	}

	return ApplyOps(ctx, req.RequestId, req.Ops)
}

// WritePolicyConfig ingests the given config into the database.
func (q *quotaAdmin) WritePolicyConfig(ctx context.Context, req *quotapb.WritePolicyConfigRequest) (rsp *quotapb.WritePolicyConfigResponse, err error) {
	defer func() { err = appstatus.GRPCifyAndLog(ctx, err) }()
	panic("implement me")
}
