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

package workflow

import (
	"context"

	"go.chromium.org/luci/cipkg/base/actions"
	"go.chromium.org/luci/cipkg/base/generators"
	"go.chromium.org/luci/cipkg/core"
)

type Builder struct {
	platforms generators.Platforms
	packages  core.PackageManager
	processor *actions.ActionProcessor
}

// NewBuilder creates a Builder to manage the standard build workflow for
// actions.Package by converting generators.Generator to actions.Package and
// execute the *core.Derivation to make the package available locally.
func NewBuilder(plats generators.Platforms, pm core.PackageManager, ap *actions.ActionProcessor) *Builder {
	return &Builder{
		platforms: plats,
		packages:  pm,
		processor: ap,
	}
}

// Build triggers the standard workflow converting generators.Generator to
// actions.Package which are available in the storage.
func (b *Builder) Build(ctx context.Context, e *PackageExecutor, g generators.Generator) (actions.Package, error) {
	pkgs, err := b.BuildAll(ctx, e, []generators.Generator{g})
	if err != nil {
		return actions.Package{}, err
	}
	return pkgs[0], nil
}

// BuildAll triggers the standard workflow converting []generators.Generator to
// []actions.Package which are available in the storage.
func (b *Builder) BuildAll(ctx context.Context, e *PackageExecutor, gs []generators.Generator) ([]actions.Package, error) {
	pkgs, err := b.GeneratePackages(ctx, gs)
	if err != nil {
		return nil, err
	}

	if err := b.BuildPackages(ctx, e, pkgs); err != nil {
		return nil, err
	}

	return pkgs, nil
}

// GeneratePackages triggers the standard workflow converting
// []generators.Generator to []actions.Package without building them.
func (b *Builder) GeneratePackages(ctx context.Context, gs []generators.Generator) ([]actions.Package, error) {
	// generators.Generator -> *core.Action
	var acts []*core.Action
	for _, g := range gs {
		a, err := g.Generate(ctx, b.platforms)
		if err != nil {
			return nil, err
		}

		acts = append(acts, a)
	}

	// *core.Action -> actions.Package
	var pkgs []actions.Package
	for _, a := range acts {
		pkg, err := b.processor.Process(b.platforms.Build.String(), b.packages, a)
		if err != nil {
			return nil, err
		}
		pkgs = append(pkgs, pkg)
	}

	return pkgs, nil
}

// BuildPackages builds the packages and make all packages available in the
// storage.
func (b *Builder) BuildPackages(ctx context.Context, e *PackageExecutor, pkgs []actions.Package) error {
	s := NewExecutionScheduler(pkgs)
	defer e.Release()

	for {
		pkg, ok := s.Next(ctx)
		if !ok {
			break
		}

		err := func() (err error) {
			pkgs, err := e.Prepare(ctx, pkg)
			if err != nil {
				return err
			}
			return e.Execute(ctx, pkgs)
		}()
		s.Done(ctx, pkg.DerivationID, err)

		if err != nil {
			return err
		}
	}

	return nil
}
