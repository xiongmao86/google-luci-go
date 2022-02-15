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

package requirement

import (
	"context"
	"math/rand"
	"testing"

	"go.chromium.org/luci/auth/identity"
	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"
	"google.golang.org/protobuf/types/known/timestamppb"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/proto/gerrit"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestIsModeAllowed(t *testing.T) {
	Convey("isModeAllowed works", t, func() {
		Convey("when the mode is allowed", func() {
			So(isModeAllowed(run.DryRun, []string{string(run.FullRun), string(run.DryRun)}), ShouldBeTrue)
		})
		Convey("when the mode is not allowed", func() {
			So(isModeAllowed(run.DryRun, []string{string(run.FullRun), string(run.QuickDryRun)}), ShouldBeFalse)
		})
	})
}

func TestMakeDefinition(t *testing.T) {
	Convey("makeDefinition works", t, func() {
		valid := "a/b/c"
		alternateValid := "a/b/x"

		empty := ""

		def := makeDefinition(valid, empty, false)

		So(def.DisableReuse, ShouldBeFalse)
		So(def.EquivalentTo, ShouldBeNil)

		def = makeDefinition(valid, empty, true)

		So(def.DisableReuse, ShouldBeTrue)
		So(def.EquivalentTo, ShouldBeNil)

		panicker := func() { makeDefinition(empty, empty, false) }
		So(panicker, ShouldPanicLike, "unexpectedly empty")

		panicker = func() { makeDefinition(empty, valid, false) }
		So(panicker, ShouldPanicLike, "unexpectedly empty")

		def = makeDefinition(valid, alternateValid, false)
		So(def.DisableReuse, ShouldBeFalse)
		So(def.EquivalentTo, ShouldNotBeNil)
	})
}

func TestMakeBuildbucketDefinition(t *testing.T) {
	Convey("makeBuildbucketDefinition works", t, func() {
		valid := "a/b/c"
		invalidShort := "d/e"
		invalidLong := "f/g/h/i"

		Convey("with a valid builder", func() {
			def := makeBuildbucketDefinition(valid)

			So(def, ShouldResembleProto, &tryjob.Definition{
				Backend: &tryjob.Definition_Buildbucket_{
					Buildbucket: &tryjob.Definition_Buildbucket{
						Host: "cr-buildbucket.appspot.com",
						Builder: &buildbucketpb.BuilderID{
							Project: "a",
							Bucket:  "b",
							Builder: "c",
						},
					},
				},
			})
		})
		Convey("with a invalid builders", func() {
			So(func() { makeBuildbucketDefinition(invalidShort) }, ShouldPanicLike, "unexpected format")
			So(func() { makeBuildbucketDefinition(invalidLong) }, ShouldPanicLike, "unexpected format")
		})
	})
}

func TestCompute(t *testing.T) {
	Convey("Compute works", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()

		Convey("with a minimal test case", func() {
			in := mockComputeInput{}.Generate(ctx, mockBuilderConfig{Name: "luci/test/builder1"})

			res, err := Compute(ctx, in)
			So(err, ShouldBeNil)
			So(res.ComputationFailure, ShouldBeNil)

			req := res.Requirement
			So(req.Definitions, ShouldHaveLength, 1)

			builder := req.Definitions[0].Backend.(*tryjob.Definition_Buildbucket_).Buildbucket.Builder
			So(builder.Project, ShouldEqual, "luci")
			So(builder.Bucket, ShouldEqual, "test")
			So(builder.Builder, ShouldEqual, "builder1")
		})
		Convey("includes undefined builder", func() {
			in := mockComputeInput{}.Generate(ctx, mockBuilderConfig{Name: "luci/test/builder1"})
			in.CLs[0].Detail.Metadata = append(in.CLs[0].Detail.Metadata, &changelist.StringPair{Key: "Cq-Include-Trybots", Value: "luci/test:unlisted"})

			res, err := Compute(ctx, in)
			So(err, ShouldBeNil)
			So(res.OK(), ShouldBeFalse)
			So(res.ComputationFailure.Reason(), ShouldContainSubstring, "builder")
			So(res.ComputationFailure.Reason(), ShouldContainSubstring, "not defined")
		})
		Convey("includes unauthorized builder", func() {
			in := mockComputeInput{}.Generate(ctx, mockBuilderConfig{
				Name:      "luci/test/builder1",
				Allowlist: "secret-group",
			})
			in.CLs[0].Detail.Metadata = append(in.CLs[0].Detail.Metadata, &changelist.StringPair{Key: "Cq-Include-Trybots", Value: "luci/test:builder1"})

			res, err := Compute(ctx, in)
			So(err, ShouldBeNil)
			So(res.OK(), ShouldBeFalse)
			So(res.ComputationFailure.Reason(), ShouldContainSubstring, "not allowed to trigger")
		})
		Convey("with includable-only builder", func() {
			in := mockComputeInput{}.Generate(ctx,
				mockBuilderConfig{Name: "luci/test/builder1"},
				mockBuilderConfig{Name: "luci/test/builder2", IncludableOnly: true},
			)
			Convey("skips by default", func() {
				res, err := Compute(ctx, in)
				So(err, ShouldBeNil)
				So(res.ComputationFailure, ShouldBeNil)

				req := res.Requirement
				So(req.Definitions, ShouldHaveLength, 1)

				builder := req.Definitions[0].Backend.(*tryjob.Definition_Buildbucket_).Buildbucket.Builder
				So(builder.Project, ShouldEqual, "luci")
				So(builder.Bucket, ShouldEqual, "test")
				So(builder.Builder, ShouldEqual, "builder1")
			})
			Convey("included", func() {
				in.CLs[0].Detail.Metadata = append(in.CLs[0].Detail.Metadata, &changelist.StringPair{Key: "Cq-Include-Trybots", Value: "luci/test:builder2"})
				res, err := Compute(ctx, in)
				So(err, ShouldBeNil)
				So(res.ComputationFailure, ShouldBeNil)

				req := res.Requirement
				So(req.Definitions, ShouldHaveLength, 2)
				for _, def := range req.Definitions {
					builder := def.Backend.(*tryjob.Definition_Buildbucket_).Buildbucket.Builder
					So(builder.Project, ShouldEqual, "luci")
					So(builder.Bucket, ShouldEqual, "test")
					So([]string{"builder1", "builder2"}, ShouldContain, builder.Builder)
				}
			})
		})
		Convey("includes equivalent builder explicitly", func() {
			Convey("unauthorized", func() {
				in := mockComputeInput{}.Generate(ctx, mockBuilderConfig{
					Name:          "luci/test/builder1",
					Allowlist:     "secret-group",
					EquiName:      "luci/test/equibuilder",
					EquiAllowlist: "other-secret-group",
				})
				in.CLs[0].Detail.Metadata = append(in.CLs[0].Detail.Metadata, &changelist.StringPair{Key: "Cq-Include-Trybots", Value: "luci/test:equibuilder"})

				res, err := Compute(ctx, in)
				So(err, ShouldBeNil)
				So(res.OK(), ShouldBeFalse)
				So(res.ComputationFailure.Reason(), ShouldContainSubstring, "not allowed to trigger")
			})
			Convey("authorized", func() {
				in := mockComputeInput{}.Generate(ctx, mockBuilderConfig{
					Name:          "luci/test/builder1",
					Allowlist:     "secret-group",
					EquiName:      "luci/test/equibuilder",
					EquiAllowlist: "", // Allow everyone
				})
				in.CLs[0].Detail.Metadata = append(in.CLs[0].Detail.Metadata, &changelist.StringPair{Key: "Cq-Include-Trybots", Value: "luci/test:equibuilder"})

				res, err := Compute(ctx, in)
				So(err, ShouldBeNil)
				So(res.ComputationFailure, ShouldBeNil)

				req := res.Requirement
				So(req.Definitions, ShouldHaveLength, 1)
				for _, def := range req.Definitions {
					builder := def.Backend.(*tryjob.Definition_Buildbucket_).Buildbucket.Builder
					So(builder.Project, ShouldEqual, "luci")
					So(builder.Bucket, ShouldEqual, "test")
					So(builder.Builder, ShouldEqual, "equibuilder")
				}
			})
		})
		Convey("experimental", func() {
			in := mockComputeInput{}.Generate(ctx,
				mockBuilderConfig{Name: "luci/test/expbuilder", ExperimentPercentage: 100},
				// HACK: Simulate an experimental builder not being
				// selected, deterministically.
				// By default 0 means the builder is not experimental, and
				// anything greater than zero would make this flaky.
				mockBuilderConfig{Name: "luci/test/expbuilder-notselected", ExperimentPercentage: -1},
			)

			res, err := Compute(ctx, in)
			So(err, ShouldBeNil)
			So(res.ComputationFailure, ShouldBeNil)

			req := res.Requirement
			So(req.Definitions, ShouldHaveLength, 1)

			builder := req.Definitions[0].Backend.(*tryjob.Definition_Buildbucket_).Buildbucket.Builder
			So(builder.Project, ShouldEqual, "luci")
			So(builder.Bucket, ShouldEqual, "test")
			So(builder.Builder, ShouldEqual, "expbuilder")

		})
		Convey("with location matching", func() {
			Convey("by default accept any files", func() {
				in := mockComputeInput{}.Generate(ctx, mockBuilderConfig{Name: "luci/test/builder1"})

				res, err := Compute(ctx, in)
				So(err, ShouldBeNil)
				So(res.ComputationFailure, ShouldBeNil)

				req := res.Requirement
				So(req.Definitions, ShouldHaveLength, 1)

				builder := req.Definitions[0].Backend.(*tryjob.Definition_Buildbucket_).Buildbucket.Builder
				So(builder.Project, ShouldEqual, "luci")
				So(builder.Bucket, ShouldEqual, "test")
				So(builder.Builder, ShouldEqual, "builder1")
			})
			Convey("empty change after location exclusions skips builder", func() {
				in := mockComputeInput{}.Generate(ctx,
					mockBuilderConfig{
						Name:                  "luci/test/builder1",
						LocationRegexpExclude: []string{"https://example.com/repo/[+]/some/.+"},
					},
				)
				in.CLs[0].Detail.GetGerrit().Files = []string{
					"https://example.com/repo/+/some/directory/contains/some/file",
				}
				res, err := Compute(ctx, in)
				So(err, ShouldBeNil)
				So(res.ComputationFailure, ShouldBeNil)

				req := res.Requirement
				So(req.Definitions, ShouldHaveLength, 0)
			})
			Convey("with location regex", func() {
				in := mockComputeInput{}.Generate(ctx,
					mockBuilderConfig{
						Name:           "luci/test/builder1",
						LocationRegexp: []string{"https://example.com/repo/[+]/some/.+"},
					},
				)
				Convey("matching CL", func() {

					in.CLs[0].Detail.GetGerrit().Files = []string{
						"https://example.com/repo/+/some/directory/contains/some/file",
					}
					res, err := Compute(ctx, in)
					So(err, ShouldBeNil)
					So(res.ComputationFailure, ShouldBeNil)

					req := res.Requirement
					So(req.Definitions, ShouldHaveLength, 1)

					builder := req.Definitions[0].Backend.(*tryjob.Definition_Buildbucket_).Buildbucket.Builder
					So(builder.Project, ShouldEqual, "luci")
					So(builder.Bucket, ShouldEqual, "test")
					So(builder.Builder, ShouldEqual, "builder1")
				})
				Convey("non-matching CL", func() {
					in.CLs[0].Detail.GetGerrit().Files = []string{
						"https://example.com/repo/+/other/directory/contains/some/file",
					}
					res, err := Compute(ctx, in)
					So(err, ShouldBeNil)
					So(res.ComputationFailure, ShouldBeNil)

					req := res.Requirement
					So(req.Definitions, ShouldHaveLength, 0)
				})
			})
			Convey("with location regex and exclusion", func() {
				in := mockComputeInput{}.Generate(ctx,
					mockBuilderConfig{
						Name:                  "luci/test/builder1",
						LocationRegexp:        []string{"https://example.com/repo/[+]/some/.+"},
						LocationRegexpExclude: []string{"https://example.com/repo/[+]/some/excluded/.."},
					},
				)
				Convey("matching CL skipping builder", func() {

					in.CLs[0].Detail.GetGerrit().Files = []string{
						"https://example.com/repo/+/some/excluded/file",
					}
					res, err := Compute(ctx, in)
					So(err, ShouldBeNil)
					So(res.ComputationFailure, ShouldBeNil)
					req := res.Requirement
					So(req.Definitions, ShouldHaveLength, 0)

				})
				Convey("matching CL not skipping builder", func() {
					in.CLs[0].Detail.GetGerrit().Files = []string{
						"https://example.com/repo/+/some/excluded/file",
						"https://example.com/repo/+/some/readme.md",
					}
					res, err := Compute(ctx, in)
					So(err, ShouldBeNil)
					So(res.ComputationFailure, ShouldBeNil)

					req := res.Requirement
					So(req.Definitions, ShouldHaveLength, 1)

					builder := req.Definitions[0].Backend.(*tryjob.Definition_Buildbucket_).Buildbucket.Builder
					So(builder.Project, ShouldEqual, "luci")
					So(builder.Bucket, ShouldEqual, "test")
					So(builder.Builder, ShouldEqual, "builder1")
				})
			})
		})
	})
}

type mockBuilderConfig struct {
	Name                  string
	Allowlist             string
	IncludableOnly        bool
	EquiName              string
	EquiAllowlist         string
	ExperimentPercentage  float32
	LocationRegexp        []string
	LocationRegexpExclude []string
}

func (mbc mockBuilderConfig) Generate(ctx context.Context) *config.Verifiers_Tryjob_Builder {
	ret := &config.Verifiers_Tryjob_Builder{
		Name:                  mbc.Name,
		IncludableOnly:        mbc.IncludableOnly,
		LocationRegexp:        mbc.LocationRegexp,
		LocationRegexpExclude: mbc.LocationRegexpExclude,
	}
	if mbc.Allowlist != "" {
		ret.OwnerWhitelistGroup = []string{mbc.Allowlist}
	}
	if mbc.EquiName != "" {
		ret.EquivalentTo = &config.Verifiers_Tryjob_EquivalentBuilder{
			Name:                mbc.EquiName,
			OwnerWhitelistGroup: mbc.EquiAllowlist,
		}
	}
	if mbc.ExperimentPercentage != 0 {
		ret.ExperimentPercentage = mbc.ExperimentPercentage
	}
	return ret
}

type mockComputeInput struct{}

func (mci mockComputeInput) Generate(ctx context.Context, builderConfigs ...mockBuilderConfig) Input {
	rand := rand.New(rand.NewSource(42))

	var builders []*config.Verifiers_Tryjob_Builder
	for _, bc := range builderConfigs {
		builders = append(builders, bc.Generate(ctx))
	}

	return Input{
		ConfigGroup: &prjcfg.ConfigGroup{
			Content: &config.ConfigGroup{
				Verifiers: &config.Verifiers{
					Tryjob: &config.Verifiers_Tryjob{
						RetryConfig: &config.Verifiers_Tryjob_RetryConfig{
							SingleQuota: 2,
							GlobalQuota: 8,
						},
						Builders: builders,
					},
				},
			},
		},
		RunOwner:   identity.Identity("user:someuser@example.com"),
		RunMode:    run.DryRun,
		RunOptions: &run.Options{},
		CLs: []*run.RunCL{
			{
				ID:         common.CLID(rand.Int63()),
				ExternalID: changelist.MustGobID("test.googlesource.com", 123456789),
				Trigger: &run.Trigger{
					Time: timestamppb.New(clock.Now(ctx)),
				},
				Detail: &changelist.Snapshot{
					Kind: &changelist.Snapshot_Gerrit{
						Gerrit: &changelist.Gerrit{
							Info: &gerrit.ChangeInfo{
								Owner: &gerrit.AccountInfo{
									Email: "someuser@example.com",
								},
							},
							Files: []string{"https://example.org/repo/+/readme.md"},
						},
					},
					Metadata: []*changelist.StringPair{}},
			},
		},
	}
}
