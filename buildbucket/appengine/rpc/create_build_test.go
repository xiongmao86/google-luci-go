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
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/structpb"

	"go.chromium.org/luci/buildbucket/appengine/internal/config"
	"go.chromium.org/luci/buildbucket/appengine/internal/metrics"
	"go.chromium.org/luci/buildbucket/appengine/model"
	pb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/data/rand/mathrand"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/gae/filter/txndefer"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"
	"go.chromium.org/luci/server/tq"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func validCreateBuildRequest() *pb.CreateBuildRequest {
	return &pb.CreateBuildRequest{
		Build: &pb.Build{
			Builder: &pb.BuilderID{
				Project: "project",
				Bucket:  "bucket",
				Builder: "builder",
			},
			Infra: &pb.BuildInfra{
				Bbagent: &pb.BuildInfra_BBAgent{
					PayloadPath: "kitchen-checkout",
					CacheDir:    "cache",
				},
				Buildbucket: &pb.BuildInfra_Buildbucket{
					Agent: &pb.BuildInfra_Buildbucket_Agent{
						Source: &pb.BuildInfra_Buildbucket_Agent_Source{
							DataType: &pb.BuildInfra_Buildbucket_Agent_Source_Cipd{
								Cipd: &pb.BuildInfra_Buildbucket_Agent_Source_CIPD{
									Package: "infra/tools/luci/bbagent/${platform}",
									Version: "canary-version",
									Server:  "cipd server",
								},
							},
						},
						Input: &pb.BuildInfra_Buildbucket_Agent_Input{
							Data: map[string]*pb.InputDataRef{
								"path_a": {
									DataType: &pb.InputDataRef_Cipd{
										Cipd: &pb.InputDataRef_CIPD{
											Specs: []*pb.InputDataRef_CIPD_PkgSpec{{Package: "pkg_a", Version: "latest"}},
										},
									},
									OnPath: []string{"path_a/bin", "path_a"},
								},
								"path_b": {
									DataType: &pb.InputDataRef_Cipd{
										Cipd: &pb.InputDataRef_CIPD{
											Specs: []*pb.InputDataRef_CIPD_PkgSpec{{Package: "pkg_b", Version: "latest"}},
										},
									},
									OnPath: []string{"path_b/bin", "path_b"},
								},
							},
						},
					},
				},
				Swarming: &pb.BuildInfra_Swarming{
					Hostname: "host",
					Priority: 25,
					TaskDimensions: []*pb.RequestedDimension{
						{
							Key:   "key",
							Value: "value",
						},
					},
					Caches: []*pb.BuildInfra_Swarming_CacheEntry{
						{
							Name: "builder_1809c38861a9996b1748e4640234fbd089992359f6f23f62f68deb98528f5f2b_v2",
							Path: "builder",
							WaitForWarmCache: &durationpb.Duration{
								Seconds: 240,
							},
						},
					},
				},
				Logdog: &pb.BuildInfra_LogDog{
					Hostname: "host",
					Project:  "project",
				},
				Resultdb: &pb.BuildInfra_ResultDB{
					Hostname: "host",
				},
			},
			Input: &pb.Build_Input{
				Properties: &structpb.Struct{
					Fields: map[string]*structpb.Value{
						"key": {
							Kind: &structpb.Value_StringValue{
								StringValue: "value",
							},
						},
					},
				},
				GerritChanges: []*pb.GerritChange{
					{
						Host:     "h1",
						Project:  "b",
						Change:   1,
						Patchset: 1,
					},
				},
				Experiments: []string{"customized.exp.name", "luci.wellknown.exp"},
			},
			Exe: &pb.Executable{
				Cmd: []string{"recipes"},
			},
		},
		RequestId: "request_id",
	}
}

func TestValidateCreateBuildRequest(t *testing.T) {
	t.Parallel()
	Convey("validateCreateBuildRequest", t, func() {
		req := validCreateBuildRequest()
		wellknownExps := stringset.NewFromSlice("luci.wellknown.exp")

		Convey("works", func() {
			_, err := validateCreateBuildRequest(wellknownExps, req)
			So(err, ShouldBeNil)
		})

		Convey("mask", func() {
			req.Mask = &pb.BuildMask{
				Fields: &fieldmaskpb.FieldMask{
					Paths: []string{
						"invalid",
					},
				},
			}
			_, err := validateCreateBuildRequest(wellknownExps, req)
			So(err, ShouldErrLike, `invalid mask`)
		})

		Convey("RequestID", func() {
			req.RequestId = "request/id"
			_, err := validateCreateBuildRequest(wellknownExps, req)
			So(err, ShouldErrLike, `request_id cannot contain '/'`)
		})

		Convey("Build", func() {
			Convey("Builder", func() {
				Convey("invalid Builder", func() {
					req.Build.Builder = &pb.BuilderID{
						Project: "project",
					}
					_, err := validateCreateBuildRequest(wellknownExps, req)
					So(err, ShouldErrLike, `build: builder: bucket is required`)
				})
				Convey("w/o Builder", func() {
					req.Build.Builder = nil
					_, err := validateCreateBuildRequest(wellknownExps, req)
					So(err, ShouldErrLike, `build: builder is required`)
				})
			})

			Convey("Exe", func() {
				Convey("cipd_package", func() {
					req.Build.Exe = &pb.Executable{
						CipdPackage: "Invalid",
					}
					_, err := validateCreateBuildRequest(wellknownExps, req)
					So(err, ShouldErrLike, `build: exe: cipd_package`)
				})
				Convey("cipd_version", func() {
					req.Build.Exe = &pb.Executable{
						CipdPackage: "valid/package/name",
						CipdVersion: "+100",
					}
					_, err := validateCreateBuildRequest(wellknownExps, req)
					So(err, ShouldErrLike, `build: exe: cipd_version`)
				})
			})

			Convey("Input", func() {
				Convey("unspecified", func() {
					req.Build.Input = nil
					_, err := validateCreateBuildRequest(wellknownExps, req)
					So(err, ShouldErrLike, `build: input: unspecified`)
				})
				Convey("gerrit_changes", func() {
					req.Build.Input.GerritChanges = []*pb.GerritChange{
						{
							Host: "host",
						},
					}
					_, err := validateCreateBuildRequest(wellknownExps, req)
					So(err, ShouldErrLike, `build: input: gerrit_changes`)
				})
				Convey("gitiles_commit", func() {
					req.Build.Input.GitilesCommit = &pb.GitilesCommit{
						Host: "host",
					}
					_, err := validateCreateBuildRequest(wellknownExps, req)
					So(err, ShouldErrLike, `build: input: gitiles_commit`)
				})
				Convey("properties", func() {
					req.Build.Input.Properties = &structpb.Struct{
						Fields: map[string]*structpb.Value{
							"$recipe_engine/buildbucket": {
								Kind: &structpb.Value_StringValue{
									StringValue: "value",
								},
							},
						},
					}
					_, err := validateCreateBuildRequest(wellknownExps, req)
					So(err, ShouldErrLike, `build: input: properties`)
				})
				Convey("experiments", func() {
					req.Build.Input.Experiments = []string{"luci.not.wellknown"}
					_, err := validateCreateBuildRequest(wellknownExps, req)
					So(err, ShouldErrLike, `build: input: experiment "luci.not.wellknown"`)
				})
			})

			Convey("Tags", func() {
				req.Build.Tags = []*pb.StringPair{
					{
						Key:   "build_address",
						Value: "value2",
					},
				}
				_, err := validateCreateBuildRequest(wellknownExps, req)
				So(err, ShouldErrLike, `build: tags`)
			})

			Convey("Infra", func() {
				Convey("unspecified", func() {
					req.Build.Infra = nil
					_, err := validateCreateBuildRequest(wellknownExps, req)
					So(err, ShouldErrLike, `build: infra: unspecified`)
				})

				Convey("buildbucket", func() {
					Convey("unspecified", func() {
						req.Build.Infra.Buildbucket = nil
						_, err := validateCreateBuildRequest(wellknownExps, req)
						So(err, ShouldErrLike, `build: infra: buildbucket: unspecified`)
					})
					Convey("agent", func() {
						Convey("unspecified", func() {
							req.Build.Infra.Buildbucket.Agent = nil
							_, err := validateCreateBuildRequest(wellknownExps, req)
							So(err, ShouldErrLike, `build: infra: buildbucket: agent: unspecified`)
						})
						Convey("output", func() {
							req.Build.Infra.Buildbucket.Agent.Output = &pb.BuildInfra_Buildbucket_Agent_Output{}
							_, err := validateCreateBuildRequest(wellknownExps, req)
							So(err, ShouldErrLike, `build: infra: buildbucket: agent: output: should not be specified`)
						})
						Convey("input", func() {
							Convey("unspecified", func() {
								req.Build.Infra.Buildbucket.Agent.Input = nil
								_, err := validateCreateBuildRequest(wellknownExps, req)
								So(err, ShouldErrLike, `build: infra: buildbucket: agent: input: unspecified`)
							})
							Convey("package", func() {
								req.Build.Infra.Buildbucket.Agent.Input = &pb.BuildInfra_Buildbucket_Agent_Input{
									Data: map[string]*pb.InputDataRef{
										"path_a": {
											DataType: &pb.InputDataRef_Cipd{
												Cipd: &pb.InputDataRef_CIPD{
													Specs: []*pb.InputDataRef_CIPD_PkgSpec{{Package: "", Version: "latest"}},
												},
											},
										},
									},
								}
								_, err := validateCreateBuildRequest(wellknownExps, req)
								So(err, ShouldErrLike, `build: infra: buildbucket: agent: input: [path_a]: [0]: cipd.package`)
							})
							Convey("version", func() {
								req.Build.Infra.Buildbucket.Agent.Input = &pb.BuildInfra_Buildbucket_Agent_Input{
									Data: map[string]*pb.InputDataRef{
										"path_a": {
											DataType: &pb.InputDataRef_Cipd{
												Cipd: &pb.InputDataRef_CIPD{
													Specs: []*pb.InputDataRef_CIPD_PkgSpec{{Package: "a/package", Version: ""}},
												},
											},
										},
									},
								}
								_, err := validateCreateBuildRequest(wellknownExps, req)
								So(err, ShouldErrLike, `build: infra: buildbucket: agent: input: [path_a]: [0]: cipd.version`)
							})
						})
						Convey("source", func() {
							Convey("unspecified", func() {
								req.Build.Infra.Buildbucket.Agent.Source = nil
								_, err := validateCreateBuildRequest(wellknownExps, req)
								So(err, ShouldErrLike, `build: infra: buildbucket: agent: source: unspecified`)
							})
							Convey("package", func() {
								req.Build.Infra.Buildbucket.Agent.Source.GetCipd().Package = "cipd/package"
								_, err := validateCreateBuildRequest(wellknownExps, req)
								So(err, ShouldErrLike, `build: infra: buildbucket: agent: source: cipd.package`)
							})
							Convey("version", func() {
								req.Build.Infra.Buildbucket.Agent.Source.GetCipd().Version = "+100"
								_, err := validateCreateBuildRequest(wellknownExps, req)
								So(err, ShouldErrLike, `build: infra: buildbucket: agent: source: cipd.version`)
							})
						})
						Convey("purposes", func() {
							req.Build.Infra.Buildbucket.Agent.Input = &pb.BuildInfra_Buildbucket_Agent_Input{
								Data: map[string]*pb.InputDataRef{
									"path_a": {
										DataType: &pb.InputDataRef_Cipd{
											Cipd: &pb.InputDataRef_CIPD{
												Specs: []*pb.InputDataRef_CIPD_PkgSpec{{Package: "pkg_a", Version: "latest"}},
											},
										},
										OnPath: []string{"path_a/bin", "path_a"},
									},
								},
							}
							req.Build.Infra.Buildbucket.Agent.Purposes = map[string]pb.BuildInfra_Buildbucket_Agent_Purpose{
								"path_b": pb.BuildInfra_Buildbucket_Agent_PURPOSE_BBAGENT_UTILITY,
							}
							_, err := validateCreateBuildRequest(wellknownExps, req)
							So(err, ShouldErrLike, `build: infra: buildbucket: agent: purposes`)
						})
					})
					Convey("known_public_gerrit_hosts", func() {
						req.Build.Infra.Buildbucket.KnownPublicGerritHosts = []string{
							"",
						}
						_, err := validateCreateBuildRequest(wellknownExps, req)
						So(err, ShouldErrLike, `build: infra: buildbucket: known_public_gerrit_hosts`)
					})
				})

				Convey("swarming", func() {
					Convey("unspecified", func() {
						req.Build.Infra.Swarming = nil
						_, err := validateCreateBuildRequest(wellknownExps, req)
						So(err, ShouldErrLike, `build: infra: swarming: unspecified`)
					})
					Convey("hostname", func() {
						req.Build.Infra.Swarming.Hostname = ""
						_, err := validateCreateBuildRequest(wellknownExps, req)
						So(err, ShouldErrLike, `build: infra: swarming: hostname: unspecified`)
					})
					Convey("priority", func() {
						req.Build.Infra.Swarming.Priority = 500
						_, err := validateCreateBuildRequest(wellknownExps, req)
						So(err, ShouldErrLike, `build: infra: swarming: priority must be in [0, 255]`)
					})
					Convey("task_dimensions", func() {
						Convey("key", func() {
							req.Build.Infra.Swarming.TaskDimensions = []*pb.RequestedDimension{
								{
									Key: "",
								},
							}
							_, err := validateCreateBuildRequest(wellknownExps, req)
							So(err, ShouldErrLike, `build: infra: swarming: task_dimensions: [0]: key must be specified`)
						})
						Convey("value", func() {
							req.Build.Infra.Swarming.TaskDimensions = []*pb.RequestedDimension{
								{
									Key:   "key",
									Value: "",
								},
							}
							_, err := validateCreateBuildRequest(wellknownExps, req)
							So(err, ShouldErrLike, `build: infra: swarming: task_dimensions: [0]: value must be specified`)
						})
						Convey("expiration", func() {
							req.Build.Infra.Swarming.TaskDimensions = []*pb.RequestedDimension{
								{
									Key:   "key",
									Value: "value",
									Expiration: &durationpb.Duration{
										Seconds: 200,
									},
								},
							}
							_, err := validateCreateBuildRequest(wellknownExps, req)
							So(err, ShouldErrLike, `build: infra: swarming: task_dimensions: [0]: expiration:`)
						})
					})
				})

				Convey("logdog", func() {
					Convey("unspecified", func() {
						req.Build.Infra.Logdog = nil
						_, err := validateCreateBuildRequest(wellknownExps, req)
						So(err, ShouldErrLike, `build: infra: logdog: unspecified`)
					})
					Convey("hostname", func() {
						req.Build.Infra.Logdog.Hostname = ""
						_, err := validateCreateBuildRequest(wellknownExps, req)
						So(err, ShouldErrLike, `build: infra: logdog: hostname: unspecified`)
					})
				})

				Convey("resultdb", func() {
					Convey("hostname", func() {
						req.Build.Infra.Resultdb.Hostname = ""
						_, err := validateCreateBuildRequest(wellknownExps, req)
						So(err, ShouldErrLike, `build: infra: resultdb: hostname: unspecified`)
					})
				})

				Convey("backend", func() {
					Convey("should not specified", func() {
						req.Build.Infra.Backend = &pb.BuildInfra_Backend{}
						_, err := validateCreateBuildRequest(wellknownExps, req)
						So(err, ShouldErrLike, `build: infra: backend: should not be specified`)
					})
				})
			})

			Convey("unspecified", func() {
				req.Build = nil
				_, err := validateCreateBuildRequest(wellknownExps, req)
				So(err, ShouldErrLike, `build: unspecified`)
			})
		})
	})

}

func TestCreatBuild(t *testing.T) {
	Convey("CreatBuild", t, func() {
		srv := &Builds{}
		ctx := txndefer.FilterRDS(memory.Use(context.Background()))
		ctx = metrics.WithServiceInfo(ctx, "svc", "job", "ins")
		ctx = mathrand.Set(ctx, rand.New(rand.NewSource(0)))
		ctx, _ = testclock.UseTime(ctx, testclock.TestRecentTimeUTC)
		ctx, sch := tq.TestingContext(ctx, nil)
		datastore.GetTestable(ctx).AutoIndex(true)
		datastore.GetTestable(ctx).Consistent(true)
		ctx = auth.WithState(ctx, &authtest.FakeState{
			Identity: "user:caller@example.com",
		})
		So(config.SetTestSettingsCfg(ctx, &pb.SettingsCfg{
			Experiment: &pb.ExperimentSettings{
				Experiments: []*pb.ExperimentSettings_Experiment{
					{
						Name: "luci.wellknown.exp",
					},
				},
			},
		}), ShouldBeNil)
		req := validCreateBuildRequest()

		Convey("passes", func() {
			ctx = auth.WithState(ctx, &authtest.FakeState{
				Identity: "user:someone@example.com",
				IdentityPermissions: []authtest.RealmPermission{
					{Realm: "project:bucket", Permission: permCreateBuild},
				},
			})

			putBuilder(ctx, "project", "bucket", "builder")
			putBucket(ctx, "project", "bucket", nil, nil)
			b, err := srv.CreateBuild(ctx, req)
			So(b, ShouldNotBeNil)
			So(err, ShouldBeNil)
			So(sch.Tasks(), ShouldHaveLength, 1)

			// Check datastore.
			bld := &model.Build{ID: b.Id}
			So(datastore.Get(ctx, bld), ShouldBeNil)
		})

		Convey("fails", func() {
			Convey("permission denied", func() {
				bld, err := srv.CreateBuild(ctx, req)
				So(bld, ShouldBeNil)
				So(err, ShouldErrLike, `creator does not have permission to create build in realm "project:bucket"`)
			})
			Convey("invalid request", func() {
				ctx = auth.WithState(ctx, &authtest.FakeState{
					Identity: "user:someone@example.com",
					IdentityPermissions: []authtest.RealmPermission{
						{Realm: "project:bucket", Permission: permCreateBuild},
					},
				})
				req.RequestId = "request/id"
				bld, err := srv.CreateBuild(ctx, req)
				So(bld, ShouldBeNil)
				So(err, ShouldErrLike, `request_id cannot contain '/'`)
			})
		})
	})
}
