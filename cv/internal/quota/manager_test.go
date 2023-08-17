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
	"context"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/configs/prjcfg/prjcfgtest"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/server/quota/quotapb"
	"google.golang.org/protobuf/types/known/durationpb"
)

func TestManager(t *testing.T) {
	t.Parallel()

	Convey("Manager", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp(t)
		defer cancel()

		const lProject = "chromium"
		prjcfgtest.Create(ctx, lProject, &cfgpb.Config{})

		mockQuota := &mockSrvQuota{}
		qm := &Manager{qapp: mockQuota}

		Convey("WritePolicy() without any config group", func() {
			prjcfgtest.Update(ctx, lProject, &cfgpb.Config{})
			_, err := qm.WritePolicy(ctx, lProject)
			So(err, ShouldBeNil)
			So(mockQuota.policies, ShouldEqual, &quotapb.PolicyConfig{})
		})

		Convey("WritePolicy() with config groups but no run limit", func() {
			prjcfgtest.Update(ctx, lProject, &cfgpb.Config{
				ConfigGroups: []*cfgpb.ConfigGroup{
					{Name: "chromium"},
					{Name: "infra"},
				},
			})

			_, err := qm.WritePolicy(ctx, lProject)
			So(err, ShouldBeNil)
			So(mockQuota.policies, ShouldEqual, &quotapb.PolicyConfig{})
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

			_, err := qm.WritePolicy(ctx, lProject)
			So(err, ShouldBeNil)
			So(mockQuota.policies, ShouldEqual, &quotapb.PolicyConfig{
				Policies: []*quotapb.PolicyConfig_Entry{
					{
						Key: &quotapb.PolicyKey{
							Namespace:    "chromium",
							Name:         "chromium|chromies-limit",
							ResourceType: runResource,
						},
						Policy: &quotapb.Policy{
							Default: 10,
							Limit:   10,
							Lifetime: &durationpb.Duration{
								Seconds: accountLifeTimeSeconds,
							},
						},
					},
					{
						Key: &quotapb.PolicyKey{
							Namespace:    "chromium",
							Name:         "chromium|googlers-limit",
							ResourceType: runResource,
						},
						Policy: &quotapb.Policy{
							Default: 5,
							Limit:   5,
							Lifetime: &durationpb.Duration{
								Seconds: accountLifeTimeSeconds,
							},
						},
					},
					{
						Key: &quotapb.PolicyKey{
							Namespace:    "chromium",
							Name:         "chromium|partners-limit",
							ResourceType: runResource,
						},
						Policy: &quotapb.Policy{
							Default: 4,
							Limit:   4,
							Lifetime: &durationpb.Duration{
								Seconds: accountLifeTimeSeconds,
							},
						},
					},
					{
						Key: &quotapb.PolicyKey{
							Namespace:    "chromium",
							Name:         "chromium|default",
							ResourceType: runResource,
						},
						Policy: &quotapb.Policy{
							Default: 2,
							Limit:   2,
							Lifetime: &durationpb.Duration{
								Seconds: accountLifeTimeSeconds,
							},
						},
					},
				},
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

			_, err := qm.WritePolicy(ctx, lProject)
			So(err, ShouldBeNil)
			So(mockQuota.policies, ShouldEqual, &quotapb.PolicyConfig{
				Policies: []*quotapb.PolicyConfig_Entry{
					{
						Key: &quotapb.PolicyKey{
							Namespace:    "chromium",
							Name:         "chromium|chromies-limit",
							ResourceType: runResource,
						},
						Policy: &quotapb.Policy{
							Default: 10,
							Limit:   10,
							Lifetime: &durationpb.Duration{
								Seconds: accountLifeTimeSeconds,
							},
						},
					},
					{
						Key: &quotapb.PolicyKey{
							Namespace:    "chromium",
							Name:         "chromium|default",
							ResourceType: runResource,
						},
						Policy: &quotapb.Policy{
							Default: 2,
							Limit:   2,
							Lifetime: &durationpb.Duration{
								Seconds: accountLifeTimeSeconds,
							},
						},
					},
				},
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

			_, err := qm.WritePolicy(ctx, lProject)
			So(err, ShouldBeNil)
			So(mockQuota.policies, ShouldEqual, &quotapb.PolicyConfig{
				Policies: []*quotapb.PolicyConfig_Entry{
					{
						Key: &quotapb.PolicyKey{
							Namespace:    "chromium",
							Name:         "chromium|chromies-limit",
							ResourceType: runResource,
						},
						Policy: &quotapb.Policy{
							Default: 0,
							Limit:   0,
							Lifetime: &durationpb.Duration{
								Seconds: accountLifeTimeSeconds,
							},
						},
					},
					{
						Key: &quotapb.PolicyKey{
							Namespace:    "chromium",
							Name:         "chromium|default",
							ResourceType: runResource,
						},
						Policy: &quotapb.Policy{
							Default: 2,
							Limit:   2,
							Lifetime: &durationpb.Duration{
								Seconds: accountLifeTimeSeconds,
							},
						},
					},
				},
			})
		})
	})
}

type mockSrvQuota struct {
	realm    string
	policies *quotapb.PolicyConfig
}

func (srvquota *mockSrvQuota) LoadPoliciesAuto(ctx context.Context, realm string, cfg *quotapb.PolicyConfig) (*quotapb.PolicyConfigID, error) {
	srvquota.realm = realm
	srvquota.policies = cfg
	return nil, nil
}
