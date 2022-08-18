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

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/emptypb"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/server/auth"

	"go.chromium.org/luci/server/quota/quotapb"
)

// Ensure quotaAdmin implements QuotaAdminServer at compile-time.
var _ quotapb.QuotaAdminServer = &quotaAdmin{}

// quotaAdmin implements quotapb.QuotaAdminServer.
type quotaAdmin struct {
	readerGroup string
	writerGroup string
}

func check(ctx context.Context, methodName string, groups ...string) error {
	switch is, err := auth.IsMember(ctx, groups...); {
	case err != nil:
		return errors.Annotate(err, "auth.IsMember").Err()
	case is:
		logging.Debugf(ctx, "%s called %q", auth.CurrentIdentity(ctx), methodName)
		return nil
	default:
		return appstatus.Errorf(codes.PermissionDenied, "unauthorized user %s", auth.CurrentIdentity(ctx))
	}
}

// Get returns the available resources for the given policy.
func (q *quotaAdmin) GetAccounts(ctx context.Context, req *quotapb.GetAccountsRequest) (ret *quotapb.GetAccountsResponse, err error) {
	defer func() { err = appstatus.GRPCifyAndLog(ctx, err) }()
	if err = check(ctx, "GetAccounts", q.readerGroup, q.writerGroup); err != nil {
		return
	}

	panic("implement me")
}

// Adjust updates the available resources for the given policy.
func (q *quotaAdmin) Adjust(ctx context.Context, req *quotapb.AdjustRequest) (ret *emptypb.Empty, err error) {
	defer func() { err = appstatus.GRPCifyAndLog(ctx, err) }()
	if err = check(ctx, "Adjust", q.writerGroup); err != nil {
		return
	}

	panic("implement me")
}
