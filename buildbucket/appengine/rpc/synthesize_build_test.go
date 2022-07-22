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

package rpc

import (
	"context"
	"math/rand"
	"testing"

	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/structpb"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/data/rand/mathrand"
	"go.chromium.org/luci/gae/filter/txndefer"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"

	"go.chromium.org/luci/buildbucket/appengine/internal/config"
	"go.chromium.org/luci/buildbucket/appengine/model"
	pb "go.chromium.org/luci/buildbucket/proto"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestValidateSynthesize(t *testing.T) {
	t.Parallel()

	Convey("validateSynthesize", t, func() {
		Convey("nil", func() {
			So(validateSynthesize(&pb.SynthesizeBuildRequest{}), ShouldErrLike, "builder or template_build_id is required")
		})

		Convey("invalid Builder", func() {
			req := &pb.SynthesizeBuildRequest{
				Builder: &pb.BuilderID{
					Project: "project",
					Builder: "builder",
				},
			}
			So(validateSynthesize(req), ShouldErrLike, "builder:")
		})
	})

}

func TestSynthesizeBuild(t *testing.T) {
	Convey("SynthesizeBuild", t, func() {
		srv := &Builds{}
		ctx := txndefer.FilterRDS(memory.Use(context.Background()))
		ctx = mathrand.Set(ctx, rand.New(rand.NewSource(0)))
		ctx, _ = testclock.UseTime(ctx, testclock.TestRecentTimeUTC)
		datastore.GetTestable(ctx).AutoIndex(true)
		datastore.GetTestable(ctx).Consistent(true)

		So(config.SetTestSettingsCfg(ctx, &pb.SettingsCfg{
			Resultdb: &pb.ResultDBSettings{
				Hostname: "rdbHost",
			},
			Swarming: &pb.SwarmingSettings{
				BbagentPackage: &pb.SwarmingSettings_Package{
					PackageName: "bbagent",
					Version:     "bbagent-version",
				},
				KitchenPackage: &pb.SwarmingSettings_Package{
					PackageName: "kitchen",
					Version:     "kitchen-version",
				},
			},
		}), ShouldBeNil)

		So(datastore.Put(ctx, &model.Bucket{
			ID:     "bucket",
			Parent: model.ProjectKey(ctx, "project"),
			Proto: &pb.Bucket{
				Acls: []*pb.Acl{
					{
						Identity: "user:caller@example.com",
						Role:     pb.Acl_READER,
					},
				},
			},
		}), ShouldBeNil)

		Convey("fail", func() {
			Convey("permission denied", func() {
				ctx = auth.WithState(ctx, &authtest.FakeState{
					Identity: "user:unauthorized@example.com",
				})
				req := &pb.SynthesizeBuildRequest{
					Builder: &pb.BuilderID{
						Project: "project",
						Bucket:  "bucket",
						Builder: "builder",
					},
				}
				_, err := srv.SynthesizeBuild(ctx, req)
				So(err, ShouldErrLike, "not found")
			})
		})

		Convey("pass", func() {
			So(datastore.Put(ctx, &model.Builder{
				Parent: model.BucketKey(ctx, "project", "bucket"),
				ID:     "builder",
				Config: &pb.BuilderConfig{
					Name: "builder",
				},
			}), ShouldBeNil)

			ctx = auth.WithState(ctx, &authtest.FakeState{
				Identity: "user:caller@example.com",
			})

			expected := &pb.Build{
				Builder: &pb.BuilderID{
					Project: "project",
					Bucket:  "bucket",
					Builder: "builder",
				},
				Exe: &pb.Executable{
					Cmd: []string{"recipes"},
				},
				ExecutionTimeout: &durationpb.Duration{
					Seconds: 10800,
				},
				GracePeriod: &durationpb.Duration{
					Seconds: 30,
				},
				Infra: &pb.BuildInfra{
					Bbagent: &pb.BuildInfra_BBAgent{
						CacheDir:    "cache",
						PayloadPath: "kitchen-checkout",
					},
					Buildbucket: &pb.BuildInfra_Buildbucket{
						Agent: &pb.BuildInfra_Buildbucket_Agent{
							Input: &pb.BuildInfra_Buildbucket_Agent_Input{},
						},
					},
					Logdog: &pb.BuildInfra_LogDog{
						Project: "project",
					},
					Resultdb: &pb.BuildInfra_ResultDB{
						Hostname: "rdbHost",
					},
					Swarming: &pb.BuildInfra_Swarming{
						Caches: []*pb.BuildInfra_Swarming_CacheEntry{
							{
								Name: "builder_1809c38861a9996b1748e4640234fbd089992359f6f23f62f68deb98528f5f2b_v2",
								Path: "builder",
								WaitForWarmCache: &durationpb.Duration{
									Seconds: 240,
								},
							},
						},
						Priority: 30,
					},
				},
				Input: &pb.Build_Input{
					Properties: &structpb.Struct{},
				},
				SchedulingTimeout: &durationpb.Duration{
					Seconds: 21600,
				},
				Tags: []*pb.StringPair{
					{
						Key:   "builder",
						Value: "builder",
					},
				},
			}

			Convey("template build", func() {
				So(datastore.Put(ctx, &model.Build{
					Proto: &pb.Build{
						Id: 1,
						Builder: &pb.BuilderID{
							Project: "project",
							Bucket:  "bucket",
							Builder: "builder",
						},
					},
				}), ShouldBeNil)

				req := &pb.SynthesizeBuildRequest{
					TemplateBuildId: 1,
				}
				b, err := srv.SynthesizeBuild(ctx, req)
				So(err, ShouldBeNil)

				So(b, ShouldResembleProto, expected)
			})

			Convey("builder", func() {
				So(datastore.Put(ctx, &model.Bucket{
					ID:     "bucket",
					Parent: model.ProjectKey(ctx, "project"),
					Proto: &pb.Bucket{
						Acls: []*pb.Acl{
							{
								Identity: "user:caller@example.com",
								Role:     pb.Acl_READER,
							},
						},
						Shadow: "bucket.shadow",
					},
				}), ShouldBeNil)
				req := &pb.SynthesizeBuildRequest{
					Builder: &pb.BuilderID{
						Project: "project",
						Bucket:  "bucket",
						Builder: "builder",
					},
				}
				b, err := srv.SynthesizeBuild(ctx, req)
				So(err, ShouldBeNil)

				expected.Builder.Bucket = "bucket.shadow"
				So(b, ShouldResembleProto, expected)
			})

		})
	})
}
