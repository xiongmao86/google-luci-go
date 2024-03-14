// Copyright 2024 The LUCI Authors.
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

package workflow

import (
	"context"
	"errors"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/cipkg/base/actions"
	"go.chromium.org/luci/cipkg/base/generators"
	"go.chromium.org/luci/cipkg/core"
)

func TestScheduler(t *testing.T) {
	Convey("Test scheduler", t, func() {
		ctx := context.Background()

		pm, err := NewLocalPackageManager(t.TempDir())
		So(err, ShouldBeNil)

		b := NewBuilder(generators.Platforms{}, pm, actions.NewActionProcessor())
		//execFn := func(context.Context, *ExecutionConfig, *core.Derivation) error { return nil }

		Convey("ok", func() {
			pkgs, err := b.GeneratePackages(ctx, []generators.Generator{
				&Generator{
					Name: "first",
					Dependencies: []generators.Dependency{
						{Generator: &Generator{Name: "second"}, Type: generators.DepsBuildHost, Runtime: true},
					},
				},
			})
			So(err, ShouldBeNil)

			s := NewExecutionScheduler(pkgs)

			pkg, ok := s.Next(ctx)
			So(ok, ShouldBeTrue)
			So(pkg.Action.Name, ShouldEqual, "first")
			s.Done(ctx, pkg.DerivationID, nil)

			_, ok = s.Next(ctx)
			So(ok, ShouldBeFalse)
		})

		Convey("ok - direct root deps", func() {
			second := &Generator{Name: "second"}
			pkgs, err := b.GeneratePackages(ctx, []generators.Generator{
				&Generator{
					Name: "first",
					Dependencies: []generators.Dependency{
						{Generator: second, Type: generators.DepsBuildHost, Runtime: true},
					},
				},
				second,
			})
			So(err, ShouldBeNil)

			s := NewExecutionScheduler(pkgs)

			pkg, ok := s.Next(ctx)
			So(ok, ShouldBeTrue)
			So(pkg.Action.Name, ShouldEqual, "second")
			s.Done(ctx, pkg.DerivationID, nil)

			pkg, ok = s.Next(ctx)
			So(ok, ShouldBeTrue)
			So(pkg.Action.Name, ShouldEqual, "first")
			s.Done(ctx, pkg.DerivationID, nil)

			_, ok = s.Next(ctx)
			So(ok, ShouldBeFalse)
		})

		Convey("ok - direct root deps (step)", func() {
			second := &Generator{
				Name: "second",
				Metadata: &core.Action_Metadata{
					Luciexe: &core.Action_Metadata_LUCIExe{RootStepName: "second"},
				},
			}
			pkgs, err := b.GeneratePackages(ctx, []generators.Generator{
				&Generator{
					Name: "first",
					Dependencies: []generators.Dependency{
						{Generator: second, Type: generators.DepsBuildHost, Runtime: true},
					},
				},
				second,
			})
			So(err, ShouldBeNil)

			s := NewExecutionScheduler(pkgs)

			pkg, ok := s.Next(ctx)
			So(ok, ShouldBeTrue)
			So(pkg.Action.Name, ShouldEqual, "second")
			s.Done(ctx, pkg.DerivationID, nil)

			pkg, ok = s.Next(ctx)
			So(ok, ShouldBeTrue)
			So(pkg.Action.Name, ShouldEqual, "first")
			s.Done(ctx, pkg.DerivationID, nil)

			_, ok = s.Next(ctx)
			So(ok, ShouldBeFalse)
		})

		Convey("ok - indirect root deps", func() {
			root3 := &Generator{Name: "root3"}
			root2 := &Generator{
				Name: "root2",
				Metadata: &core.Action_Metadata{
					Luciexe: &core.Action_Metadata_LUCIExe{RootStepName: "root2"},
				},
				Dependencies: []generators.Dependency{
					{Generator: root3, Type: generators.DepsBuildHost, Runtime: true},
				},
			}
			dep := &Generator{
				Name: "dep",
				Dependencies: []generators.Dependency{
					{Generator: root2, Type: generators.DepsBuildHost, Runtime: true},
				},
			}

			pkgs, err := b.GeneratePackages(ctx, []generators.Generator{
				&Generator{
					Name: "root1",
					Dependencies: []generators.Dependency{
						{Generator: dep, Type: generators.DepsBuildHost, Runtime: true},
						{Generator: root3, Type: generators.DepsBuildHost, Runtime: true},
					},
				},
				root3,
			})
			So(err, ShouldBeNil)

			s := NewExecutionScheduler(pkgs)

			pkg, ok := s.Next(ctx)
			So(ok, ShouldBeTrue)
			So(pkg.Action.Name, ShouldEqual, "root3")
			s.Done(ctx, pkg.DerivationID, nil)

			pkg, ok = s.Next(ctx)
			So(ok, ShouldBeTrue)
			So(pkg.Action.Name, ShouldEqual, "root2")
			s.Done(ctx, pkg.DerivationID, nil)

			pkg, ok = s.Next(ctx)
			So(ok, ShouldBeTrue)
			So(pkg.Action.Name, ShouldEqual, "root1")
			s.Done(ctx, pkg.DerivationID, nil)

			_, ok = s.Next(ctx)
			So(ok, ShouldBeFalse)
		})

		Convey("error", func() {
			root3 := &Generator{Name: "root3"}
			root2 := &Generator{
				Name: "root2",
				Metadata: &core.Action_Metadata{
					Luciexe: &core.Action_Metadata_LUCIExe{RootStepName: "root2"},
				},
				Dependencies: []generators.Dependency{
					{Generator: root3, Type: generators.DepsBuildHost, Runtime: true},
				},
			}
			dep := &Generator{
				Name: "dep",
				Dependencies: []generators.Dependency{
					{Generator: root2, Type: generators.DepsBuildHost, Runtime: true},
				},
			}

			pkgs, err := b.GeneratePackages(ctx, []generators.Generator{
				&Generator{
					Name: "root1",
					Dependencies: []generators.Dependency{
						{Generator: dep, Type: generators.DepsBuildHost, Runtime: true},
						{Generator: root3, Type: generators.DepsBuildHost, Runtime: true},
					},
				},
				root3,
			})
			So(err, ShouldBeNil)

			s := NewExecutionScheduler(pkgs)

			pkg, ok := s.Next(ctx)
			So(ok, ShouldBeTrue)
			So(pkg.Action.Name, ShouldEqual, "root3")
			s.Done(ctx, pkg.DerivationID, nil)

			pkg, ok = s.Next(ctx)
			So(ok, ShouldBeTrue)
			So(pkg.Action.Name, ShouldEqual, "root2")
			s.Done(ctx, pkg.DerivationID, errors.New("something wrong")) // Report error

			// root1 is cancled because root2 not available.

			_, ok = s.Next(ctx)
			So(ok, ShouldBeFalse)
		})
	})
}
