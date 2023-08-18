// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package quota

import (
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gomodule/redigo/redis"
	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/clock/testclock"
	. "go.chromium.org/luci/common/testing/assertions"
	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/configs/prjcfg/prjcfgtest"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/server/quota/quotapb"
	"go.chromium.org/luci/server/redisconn"
)

func TestManager(t *testing.T) {
	t.Parallel()

	Convey("Manager", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp(t)
		defer cancel()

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

		const lProject = "chromium"
		prjcfgtest.Create(ctx, lProject, &cfgpb.Config{})

		qm := NewManager()

		Convey("WritePolicy() without any config group", func() {
			prjcfgtest.Update(ctx, lProject, &cfgpb.Config{})
			pid, err := qm.WritePolicy(ctx, lProject)
			So(err, ShouldBeNil)
			So(pid, ShouldResembleProto, &quotapb.PolicyConfigID{
				AppId:         "cv",
				Realm:         "chromium",
				VersionScheme: 1,
				Version:       "G.rl4N<\"+qWp,L]V0Zu@K<@`PKPBR^f<DHEM3Y/^",
			})
		})

		Convey("WritePolicy() with config groups but no run limit", func() {
			prjcfgtest.Update(ctx, lProject, &cfgpb.Config{
				ConfigGroups: []*cfgpb.ConfigGroup{
					{Name: "chromium"},
					{Name: "infra"},
				},
			})

			pid, err := qm.WritePolicy(ctx, lProject)
			So(err, ShouldBeNil)
			So(pid, ShouldResembleProto, &quotapb.PolicyConfigID{
				AppId:         "cv",
				Realm:         "chromium",
				VersionScheme: 1,
				Version:       "G.rl4N<\"+qWp,L]V0Zu@K<@`PKPBR^f<DHEM3Y/^",
			})
		})

		Convey("WritePolicy() with run limit values", func() {
			prjcfgtest.Update(ctx, lProject, &cfgpb.Config{
				ConfigGroups: []*cfgpb.ConfigGroup{
					{
						Name: "chromium",
						UserLimits: []*cfgpb.UserLimit{
							{
								Name:       "chromies-limit",
								Principals: []string{"chromies", "chrome-infra"},
								Run: &cfgpb.UserLimit_Run{
									MaxActive: &cfgpb.UserLimit_Limit{
										Limit: &cfgpb.UserLimit_Limit_Value{
											Value: 10,
										},
									},
								},
							},
							{
								Name:       "googlers-limit",
								Principals: []string{"googlers"},
								Run: &cfgpb.UserLimit_Run{
									MaxActive: &cfgpb.UserLimit_Limit{
										Limit: &cfgpb.UserLimit_Limit_Value{
											Value: 5,
										},
									},
								},
							},
							{
								Name:       "partners-limit",
								Principals: []string{"partners"},
								Run: &cfgpb.UserLimit_Run{
									MaxActive: &cfgpb.UserLimit_Limit{
										Limit: &cfgpb.UserLimit_Limit_Value{
											Value: 4,
										},
									},
								},
							},
						},
						UserLimitDefault: &cfgpb.UserLimit{
							Run: &cfgpb.UserLimit_Run{
								MaxActive: &cfgpb.UserLimit_Limit{
									Limit: &cfgpb.UserLimit_Limit_Value{
										Value: 2,
									},
								},
							},
						},
					},
					{Name: "infra"},
				},
			})

			pid, err := qm.WritePolicy(ctx, lProject)
			So(err, ShouldBeNil)
			So(pid, ShouldResembleProto, &quotapb.PolicyConfigID{
				AppId:         "cv",
				Realm:         "chromium",
				VersionScheme: 1,
				Version:       "`];tj.pdI\"Xb5X,4[:f#<s[ROB?NQ\\M4lU8QCD/9",
			})
		})

		Convey("WritePolicy() with run limit defaults", func() {
			prjcfgtest.Update(ctx, lProject, &cfgpb.Config{
				ConfigGroups: []*cfgpb.ConfigGroup{
					{
						Name: "chromium",
						UserLimits: []*cfgpb.UserLimit{
							{
								Name:       "chromies-limit",
								Principals: []string{"chromies", "chrome-infra"},
								Run: &cfgpb.UserLimit_Run{
									MaxActive: &cfgpb.UserLimit_Limit{
										Limit: &cfgpb.UserLimit_Limit_Value{
											Value: 10,
										},
									},
								},
							},
						},
						UserLimitDefault: &cfgpb.UserLimit{
							Run: &cfgpb.UserLimit_Run{
								MaxActive: &cfgpb.UserLimit_Limit{
									Limit: &cfgpb.UserLimit_Limit_Value{
										Value: 2,
									},
								},
							},
						},
					},
					{Name: "infra"},
				},
			})

			pid, err := qm.WritePolicy(ctx, lProject)
			So(err, ShouldBeNil)
			So(pid, ShouldResembleProto, &quotapb.PolicyConfigID{
				AppId:         "cv",
				Realm:         "chromium",
				VersionScheme: 1,
				Version:       "\\@Q$KbrGY5*/G!qWW:J<cgjCYGW-D.c2*bcmY[k=",
			})
		})

		Convey("WritePolicy() with run limit set to unlimited", func() {
			prjcfgtest.Update(ctx, lProject, &cfgpb.Config{
				ConfigGroups: []*cfgpb.ConfigGroup{
					{
						Name: "chromium",
						UserLimits: []*cfgpb.UserLimit{
							{
								Name:       "chromies-limit",
								Principals: []string{"chromies", "chrome-infra"},
								Run: &cfgpb.UserLimit_Run{
									MaxActive: &cfgpb.UserLimit_Limit{
										Limit: &cfgpb.UserLimit_Limit_Unlimited{
											Unlimited: true,
										},
									},
								},
							},
						},
						UserLimitDefault: &cfgpb.UserLimit{
							Run: &cfgpb.UserLimit_Run{
								MaxActive: &cfgpb.UserLimit_Limit{
									Limit: &cfgpb.UserLimit_Limit_Value{
										Value: 2,
									},
								},
							},
						},
					},
					{Name: "infra"},
				},
			})

			pid, err := qm.WritePolicy(ctx, lProject)
			So(err, ShouldBeNil)
			So(pid, ShouldResembleProto, &quotapb.PolicyConfigID{
				AppId:         "cv",
				Realm:         "chromium",
				VersionScheme: 1,
				Version:       "]Pd&DYl0.I&6^mKgP)!FX7)ARs5$nbRTCTc3CWk*",
			})
		})
	})
}
