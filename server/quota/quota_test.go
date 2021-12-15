// Copyright 2021 The LUCI Authors.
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

	"go.chromium.org/luci/common/clock/testclock"

	"go.chromium.org/luci/server/quota/config"
	"go.chromium.org/luci/server/quota/database"
	pb "go.chromium.org/luci/server/quota/proto"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestQuota(t *testing.T) {
	t.Parallel()

	Convey("UpdateQuota", t, func() {
		ctx := WithConfig(context.Background(), config.NewMemory([]*pb.Policy{
			{
				Name:          "quota",
				Resources:     5,
				Replenishment: 1,
			},
			{
				Name:          "quota/${user}",
				Resources:     2,
				Replenishment: 1,
			},
		}))
		ctx, _ = testclock.UseTime(ctx, testclock.TestRecentTimeLocal)

		Convey("empty database", func() {
			db := database.NewMemory(nil)
			ctx = WithDatabase(ctx, db)

			Convey("policy not found", func() {
				up := map[string]int64{
					"fake": 0,
				}

				So(UpdateQuota(ctx, up, nil), ShouldErrLike, "not found")
				So(db.(*database.Memory).Quotas(), ShouldBeEmpty)
			})

			Convey("user not specified", func() {
				up := map[string]int64{
					"quota/${user}": 0,
				}

				So(UpdateQuota(ctx, up, nil), ShouldErrLike, "without specifying user")
				So(db.(*database.Memory).Quotas(), ShouldBeEmpty)
			})

			Convey("insufficient resources", func() {
				up := map[string]int64{
					"quota/${user}": -3,
				}
				opts := &Options{
					User: "user@example.com",
				}

				So(UpdateQuota(ctx, up, opts), ShouldErrLike, "insufficient resources")
				So(db.(*database.Memory).Quotas(), ShouldBeEmpty)
			})

			Convey("sufficient resources", func() {
				up := map[string]int64{
					"quota/${user}": -1,
				}
				opts := &Options{
					User: "user@example.com",
				}

				So(UpdateQuota(ctx, up, opts), ShouldBeNil)
				So(db.(*database.Memory).Quotas(), ShouldResemble, map[string]*database.Quota{
					"quota/user@example.com": {
						Name:      "quota/user@example.com",
						Resources: 1,
						Updated:   testclock.TestRecentTimeLocal,
					},
				})
			})

			Convey("credit zero", func() {
				up := map[string]int64{
					"quota/${user}": 0,
				}
				opts := &Options{
					User: "user@example.com",
				}

				So(UpdateQuota(ctx, up, opts), ShouldBeNil)
				So(db.(*database.Memory).Quotas(), ShouldResemble, map[string]*database.Quota{
					"quota/user@example.com": {
						Name:      "quota/user@example.com",
						Resources: 2,
						Updated:   testclock.TestRecentTimeLocal,
					},
				})
			})

			Convey("debit all", func() {
				up := map[string]int64{
					"quota/${user}": -2,
				}
				opts := &Options{
					User: "user@example.com",
				}

				So(UpdateQuota(ctx, up, opts), ShouldBeNil)
				So(db.(*database.Memory).Quotas(), ShouldResemble, map[string]*database.Quota{
					"quota/user@example.com": {
						Name:      "quota/user@example.com",
						Resources: 0,
						Updated:   testclock.TestRecentTimeLocal,
					},
				})
			})

			Convey("cap", func() {
				up := map[string]int64{
					"quota/${user}": 3,
				}
				opts := &Options{
					User: "user@example.com",
				}

				So(UpdateQuota(ctx, up, opts), ShouldBeNil)
				So(db.(*database.Memory).Quotas(), ShouldResemble, map[string]*database.Quota{
					"quota/user@example.com": {
						Name:      "quota/user@example.com",
						Resources: 2,
						Updated:   testclock.TestRecentTimeLocal,
					},
				})
			})

			Convey("successive calls", func() {
				up := map[string]int64{
					"quota/${user}": -1,
				}
				opts := &Options{
					User: "user@example.com",
				}

				So(UpdateQuota(ctx, up, opts), ShouldBeNil)
				So(UpdateQuota(ctx, up, opts), ShouldBeNil)
				So(UpdateQuota(ctx, up, opts), ShouldErrLike, "insufficient resources")
				So(db.(*database.Memory).Quotas(), ShouldResemble, map[string]*database.Quota{
					"quota/user@example.com": {
						Name:      "quota/user@example.com",
						Resources: 0,
						Updated:   testclock.TestRecentTimeLocal,
					},
				})
			})
		})

		Convey("existing database", func() {
			db := database.NewMemory([]*database.Quota{
				{
					Name:      "quota",
					Resources: 1,
					Updated:   testclock.TestRecentTimeLocal,
				},
			})
			ctx = WithDatabase(ctx, db)

			Convey("debit", func() {
				up := map[string]int64{
					"quota": -1,
				}

				So(UpdateQuota(ctx, up, nil), ShouldBeNil)
				So(db.(*database.Memory).Quotas(), ShouldResemble, map[string]*database.Quota{
					"quota": {
						Name:      "quota",
						Resources: 0,
						Updated:   testclock.TestRecentTimeLocal,
					},
				})
			})

			Convey("credit", func() {
				up := map[string]int64{
					"quota": 1,
				}

				So(UpdateQuota(ctx, up, nil), ShouldBeNil)
				So(db.(*database.Memory).Quotas(), ShouldResemble, map[string]*database.Quota{
					"quota": {
						Name:      "quota",
						Resources: 2,
						Updated:   testclock.TestRecentTimeLocal,
					},
				})
			})

			Convey("zero", func() {
				up := map[string]int64{
					"quota": 0,
				}

				So(UpdateQuota(ctx, up, nil), ShouldBeNil)
				So(db.(*database.Memory).Quotas(), ShouldResemble, map[string]*database.Quota{
					"quota": {
						Name:      "quota",
						Resources: 1,
						Updated:   testclock.TestRecentTimeLocal,
					},
				})
			})

			Convey("insufficient resources", func() {
				up := map[string]int64{
					"quota": -2,
				}

				So(UpdateQuota(ctx, up, nil), ShouldErrLike, "insufficient resources")
				So(db.(*database.Memory).Quotas(), ShouldResemble, map[string]*database.Quota{
					"quota": {
						Name:      "quota",
						Resources: 1,
						Updated:   testclock.TestRecentTimeLocal,
					},
				})
			})

			Convey("replenishment", func() {
				Convey("zero", func() {
					now := testclock.TestRecentTimeLocal.Add(time.Second)
					ctx, _ = testclock.UseTime(ctx, now)

					up := map[string]int64{
						"quota": 0,
					}

					So(UpdateQuota(ctx, up, nil), ShouldBeNil)
					So(db.(*database.Memory).Quotas(), ShouldResemble, map[string]*database.Quota{
						"quota": {
							Name:      "quota",
							Resources: 2,
							Updated:   now,
						},
					})
				})

				Convey("credit after replenishment", func() {
					now := testclock.TestRecentTimeLocal.Add(time.Second)
					ctx, _ = testclock.UseTime(ctx, now)

					up := map[string]int64{
						"quota": -2,
					}

					So(UpdateQuota(ctx, up, nil), ShouldBeNil)
					So(db.(*database.Memory).Quotas(), ShouldResemble, map[string]*database.Quota{
						"quota": {
							Name:      "quota",
							Resources: 0,
							Updated:   now,
						},
					})
				})

				Convey("last update in the future", func() {
					now := testclock.TestRecentTimeLocal.Add(-1 * time.Second)
					ctx, _ = testclock.UseTime(ctx, now)
					up := map[string]int64{
						"quota": 1,
					}

					So(UpdateQuota(ctx, up, nil), ShouldErrLike, "in the future")
					So(db.(*database.Memory).Quotas(), ShouldResemble, map[string]*database.Quota{
						"quota": {
							Name: "quota",
							Resources: 1,
							Updated: testclock.TestRecentTimeLocal,
						},
					})
				})
			})
		})
	})
}
