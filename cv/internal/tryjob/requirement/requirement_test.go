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
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"

	. "github.com/smartystreets/goconvey/convey"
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
			in := mockComputeInput{}.Generate(ctx, mockBuilderConfig{"luci/test/builder1"})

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
}

type mockBuilderConfig struct {
	Name string
}

func (mbc mockBuilderConfig) Generate(ctx context.Context) *config.Verifiers_Tryjob_Builder {
	return &config.Verifiers_Tryjob_Builder{
		Name: "luci/test/builder1",
	}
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
			},
		},
	}
}

func TestAllOwnersOnBuilderAllowlist(t *testing.T) {
	ctx := context.Background()
	group1 := "group-one"
	userA := identity.Identity("user:usera@example.com")
	userB := identity.Identity("user:userb@example.com")
	userC := identity.Identity("user:userc@example.com")

	group2 := "group-two"
	userD := identity.Identity("user:userd@example.com")

	ctx = auth.WithState(ctx, &authtest.FakeState{
		FakeDB: authtest.NewFakeDB(
			authtest.MockMembership(userA, group1),
			authtest.MockMembership(userB, group1),
			authtest.MockMembership(userC, group1),
			authtest.MockMembership(userD, group2),
		),
	})
	Convey("allOwnersOnBuilderAllowlist", t, func() {
		Convey("works", func() {
			Convey("with a single authorized user", func() {
				allowed, err := allOwnersOnBuilderAllowlist(ctx, []string{userA.Email()}, group1, group2)
				So(err, ShouldBeNil)
				So(allowed, ShouldBeTrue)
			})
			Convey("with a single unauthorized user", func() {
				allowed, err := allOwnersOnBuilderAllowlist(ctx, []string{userA.Email()}, group2)
				So(err, ShouldBeNil)
				So(allowed, ShouldBeFalse)
			})
			Convey("with no allowlists", func() {
				allowed, err := allOwnersOnBuilderAllowlist(ctx, []string{userA.Email()})
				So(err, ShouldBeNil)
				So(allowed, ShouldBeTrue)
			})
			Convey("With multiple authorized users", func() {
				allowed, err := allOwnersOnBuilderAllowlist(ctx, []string{userA.Email(), userB.Email(), userC.Email(), userD.Email()}, group1, group2)
				So(err, ShouldBeNil)
				So(allowed, ShouldBeTrue)
			})
			Convey("With multiple users, some of which are unauthorized", func() {
				allowed, err := allOwnersOnBuilderAllowlist(ctx, []string{userA.Email(), userB.Email(), userC.Email(), userD.Email()}, group1)
				So(err, ShouldBeNil)
				So(allowed, ShouldBeFalse)
			})
		})

		Convey("panics", func() {
			Convey("with nil users", func() {
				So(func() { allOwnersOnBuilderAllowlist(ctx, nil, group1) }, ShouldPanicLike, "nil user")
			})
			Convey("with zero users", func() {
				So(func() { allOwnersOnBuilderAllowlist(ctx, []string{}, group1) }, ShouldPanicLike, "nil user")
			})
		})
	})
}
