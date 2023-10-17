// Copyright 2023 The LUCI Authors.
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
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gomodule/redigo/redis"
	. "github.com/smartystreets/goconvey/convey"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/clock/testclock"
	. "go.chromium.org/luci/common/testing/assertions"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"
	"go.chromium.org/luci/server/quota/quotapb"
	"go.chromium.org/luci/server/redisconn"
)

func TestAdmin(t *testing.T) {
	t.Parallel()

	Convey("Admin", t, func() {
		ctx := context.Background()

		s, err := miniredis.Run()
		So(err, ShouldBeNil)
		defer s.Close()

		tc := testclock.New(testclock.TestRecentTimeUTC.Round(time.Microsecond))
		ctx = clock.Set(ctx, tc)

		s.SetTime(clock.Now(ctx))

		ctx = redisconn.UsePool(ctx, &redis.Pool{
			Dial: func() (redis.Conn, error) {
				return redis.Dial("tcp", s.Addr())
			},
		})

		admin := &quotaAdmin{}

		Convey("GetAccounts()", func() {
			validAccountID := &quotapb.AccountID{
				AppId:        "foo",
				Realm:        "bar",
				Namespace:    "baz",
				Name:         "qux",
				ResourceType: "quux",
			}

			invalidAccountID := &quotapb.AccountID{
				AppId:        "foo1",
				Realm:        "bar1",
				Namespace:    "baz1",
				Name:         "qux1",
				ResourceType: "quux1",
			}

			// Add test value to retrieve.
			_, err := ApplyOps(ctx, "", []*quotapb.Op{
				{
					AccountId:  validAccountID,
					RelativeTo: quotapb.Op_ZERO,
					Delta:      1,
					Options:    uint32(quotapb.Op_IGNORE_POLICY_BOUNDS),
				},
			})
			So(err, ShouldBeNil)

			request := &quotapb.GetAccountsRequest{
				Account: []*quotapb.AccountID{validAccountID, invalidAccountID},
			}

			Convey("without access", func() {
				ctx = auth.WithState(ctx, &authtest.FakeState{
					Identity: "anonymous:anonymous",
				})

				_, err := admin.GetAccounts(ctx, request)
				So(err, ShouldBeRPCPermissionDenied)
			})

			Convey("with access", func() {
				ctx = auth.WithState(ctx, &authtest.FakeState{
					Identity:       "user:admin@example.com",
					IdentityGroups: []string{allowGroup},
				})

				res, err := admin.GetAccounts(ctx, request)
				So(err, ShouldBeNil)
				So(res, ShouldResembleProto, &quotapb.GetAccountsResponse{
					Accounts: []*quotapb.GetAccountsResponse_AccountState{
						{
							Id: validAccountID,
							Account: &quotapb.Account{
								Balance:   1,
								UpdatedTs: timestamppb.New(clock.Now(ctx)),
							},
							ProjectedBalance: 1,
						},
						{
							Id: invalidAccountID,
						},
					},
				})
			})
		})
	})
}
