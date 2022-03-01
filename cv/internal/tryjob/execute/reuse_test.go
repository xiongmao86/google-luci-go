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

package execute

import (
	"testing"

	"google.golang.org/protobuf/types/known/timestamppb"

	buildbucketpb "go.chromium.org/luci/buildbucket/proto"

	recipe "go.chromium.org/luci/cv/api/recipe/v1"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"

	. "github.com/smartystreets/goconvey/convey"
)

func TestReuse(t *testing.T) {
	t.Parallel()

	Convey("canReuseTryjob works", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()

		// makeTryjob is a helper function to make a sample tryjob with a given Result.
		makeTryjob := func(result *tryjob.Result) *tryjob.Tryjob {
			tj := tryjob.MustBuildbucketID("cr-buildbucket.example.com", 1234).MustCreateIfNotExists(ctx)
			tj.Result = result
			return tj
		}

		// Example Definition, illustrating that a Definition corresponds to a
		// builder. By default, DisableReuse is false.
		def := &tryjob.Definition{
			Backend: &tryjob.Definition_Buildbucket_{
				Buildbucket: &tryjob.Definition_Buildbucket{
					Host: "cr-buildbucket.example.com",
					Builder: &buildbucketpb.BuilderID{
						Project: "chromium",
						Bucket:  "try",
						Builder: "foo",
					},
				},
			},
		}

		Convey("A simple recent tryjob with empty reuse option can be reused", func() {
			// canReuseTryjob only looks at a couple fields in tryjob, so not all
			// fields need to be populated in the example Tryjob.
			tj := makeTryjob(&tryjob.Result{
				CreateTime: timestamppb.New(ct.Clock.Now().Add(-staleTryjobAge / 2)),
				Output: &recipe.Output{
					Reuse: nil,
				},
			})
			reuse, err := canReuseTryjob(ctx, tj, def, run.FullRun)
			So(err, ShouldBeNil)
			So(reuse, ShouldBeTrue)
		})

		Convey("A tryjob is stale and can't be reused when it meets the age threshold", func() {
			tj := makeTryjob(&tryjob.Result{
				CreateTime: timestamppb.New(ct.Clock.Now().Add(-staleTryjobAge)),
				Output: &recipe.Output{
					Reuse: nil,
				},
			})
			reuse, err := canReuseTryjob(ctx, tj, def, run.FullRun)
			So(err, ShouldBeNil)
			So(reuse, ShouldBeFalse)
		})

		Convey("A tryjob can't be reused if it has a nil result.", func() {
			tj := makeTryjob(nil)
			reuse, err := canReuseTryjob(ctx, tj, def, run.FullRun)
			// And the error is not nil.
			So(err, ShouldNotBeNil)
			So(reuse, ShouldBeFalse)
		})

		Convey("A tryjob can be reused if it has nil output.", func() {
			tj := makeTryjob(&tryjob.Result{
				CreateTime: timestamppb.New(ct.Clock.Now().Add(-staleTryjobAge / 2)),
				Output:     nil,
			})
			reuse, err := canReuseTryjob(ctx, tj, def, run.FullRun)
			So(err, ShouldBeNil)
			So(reuse, ShouldBeTrue)
		})

		Convey("A tryjob can be reused if it has no Reuse rules.", func() {
			tj := makeTryjob(&tryjob.Result{
				CreateTime: timestamppb.New(ct.Clock.Now().Add(-staleTryjobAge / 2)),
				Output: &recipe.Output{
					Reuse: nil,
				},
			})
			reuse, err := canReuseTryjob(ctx, tj, def, run.FullRun)
			So(err, ShouldBeNil)
			So(reuse, ShouldBeTrue)
		})

		Convey("A tryjob cannot be reused if ModeRegexp matches and deny is true", func() {
			tj := makeTryjob(&tryjob.Result{
				CreateTime: timestamppb.New(ct.Clock.Now().Add(-staleTryjobAge / 2)),
				Output: &recipe.Output{
					Reuse: []*recipe.Output_Reuse{
						&recipe.Output_Reuse{ModeRegexp: ".*", Deny: true},
					},
				},
			})
			reuse, err := canReuseTryjob(ctx, tj, def, run.FullRun)
			So(err, ShouldBeNil)
			So(reuse, ShouldBeFalse)
		})

		Convey("A tryjob can be reused if ModeRegexp matches and deny is false", func() {
			tj := makeTryjob(&tryjob.Result{
				CreateTime: timestamppb.New(ct.Clock.Now().Add(-staleTryjobAge / 2)),
				Output: &recipe.Output{
					Reuse: []*recipe.Output_Reuse{
						&recipe.Output_Reuse{ModeRegexp: ".*", Deny: false},
					},
				},
			})
			reuse, err := canReuseTryjob(ctx, tj, def, run.FullRun)
			So(err, ShouldBeNil)
			So(reuse, ShouldBeTrue)
		})

		Convey("A tryjob cannot be reused if ModeRegexp doesn't match", func() {
			tj := makeTryjob(&tryjob.Result{
				CreateTime: timestamppb.New(ct.Clock.Now().Add(-staleTryjobAge / 2)),
				Output: &recipe.Output{
					Reuse: []*recipe.Output_Reuse{
						&recipe.Output_Reuse{ModeRegexp: "DRY_RUN", Deny: false},
					},
				},
			})
			reuse, err := canReuseTryjob(ctx, tj, def, run.FullRun)
			So(err, ShouldBeNil)
			So(reuse, ShouldBeFalse)
		})

		Convey("Multiple rules can be listed, the first match is used", func() {
			tj := makeTryjob(&tryjob.Result{
				CreateTime: timestamppb.New(ct.Clock.Now().Add(-staleTryjobAge / 2)),
				Output: &recipe.Output{
					Reuse: []*recipe.Output_Reuse{
						&recipe.Output_Reuse{ModeRegexp: "DRY_RUN", Deny: true},
						&recipe.Output_Reuse{ModeRegexp: ".*_RUN", Deny: false},
					},
				},
			})
			reuse, err := canReuseTryjob(ctx, tj, def, run.FullRun)
			So(err, ShouldBeNil)
			So(reuse, ShouldBeTrue)
		})
	})
}
