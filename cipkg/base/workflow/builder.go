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
	"io"
	"slices"

	"go.chromium.org/luci/cipkg/base/actions"
	"go.chromium.org/luci/cipkg/base/generators"
	"go.chromium.org/luci/cipkg/core"
	"go.chromium.org/luci/common/exec"
)

type PreExecuteHook func(ctx context.Context, pkg actions.Package) error

// ExecutionConfig includes all configs for Executor.
type ExecutionConfig struct {
	OutputDir  string
	WorkingDir string

	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Executor is the function interface for executing the provided
// derivation. This can be subject to the platform or using sandbox for
// isolation.
type Executor func(ctx context.Context, cfg *ExecutionConfig, drv *core.Derivation) error

// Execute is the default Executor which runs the command presented by the
// derivation.
func Execute(ctx context.Context, cfg *ExecutionConfig, drv *core.Derivation) error {
	cmd := exec.CommandContext(ctx, drv.Args[0], drv.Args[1:]...)
	cmd.Path = drv.Args[0]
	cmd.Dir = cfg.WorkingDir
	cmd.Stdin = cfg.Stdin
	cmd.Stdout = cfg.Stdout
	cmd.Stderr = cfg.Stderr
	cmd.Env = slices.Clone(drv.Env)

	// Set out last to make sure it won't be overridden.
	cmd.Env = append(cmd.Env, "out="+cfg.OutputDir)
	return cmd.Run()
}

type Builder struct {
	platforms generators.Platforms
	packages  core.PackageManager
	processor *actions.ActionProcessor

	preExecFn PreExecuteHook
	execFn    Executor
}

// NewBuilder creates a Builder to manage the standard build workflow for
// actions.Package by converting generators.Generator to actions.Package and
// execute the *core.Derivation to make the package available locally.
func NewBuilder(plats generators.Platforms, pm core.PackageManager, ap *actions.ActionProcessor) *Builder {
	return &Builder{
		platforms: plats,
		packages:  pm,
		processor: ap,

		execFn: Execute,
	}
}

// SetPreExecuteHook sets the PreExecuteHook for Builder before execution.
// See also: ExecutionPlan.
func (b *Builder) SetPreExecuteHook(preExecFn PreExecuteHook) {
	b.preExecFn = preExecFn
}

// SetExecutor sets the Executor for Builder when execution *core.Derivation.
// See also: ExecutionPlan.
func (b *Builder) SetExecutor(execFn Executor) {
	b.execFn = execFn
}

// Build triggers the standard workflow converting generators.Generator to
// actions.Package which are available in the storage.
func (b *Builder) Build(ctx context.Context, buildTempDir string, g generators.Generator) (actions.Package, error) {
	pkgs, err := b.BuildAll(ctx, buildTempDir, []generators.Generator{g})
	if err != nil {
		return actions.Package{}, err
	}
	return pkgs[0], nil
}

// BuildAll triggers the standard workflow converting []generators.Generator to
// []actions.Package which are available in the storage.
func (b *Builder) BuildAll(ctx context.Context, buildTempDir string, gs []generators.Generator) ([]actions.Package, error) {
	pkgs, err := b.GeneratePackages(ctx, gs)
	if err != nil {
		return nil, err
	}

	if err := b.BuildPackages(ctx, buildTempDir, pkgs); err != nil {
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
func (b *Builder) BuildPackages(ctx context.Context, buildTempDir string, pkgs []actions.Package) error {
	// Make actions.Package available
	// plan := NewBuildPlan(pkgs)
	// pe := NewPackageExecutor()
	// for plan.Next(ctx, func(pkg actions.Package) error {
	// 	pkgs, err := pe.Prepare(ctx, pkg, b.preExecFn)
	// 	if err != nil {
	// 		return err
	// 	}
	// 	return pe.Execute(ctx, buildTempDir, b.execFn, pkgs)
	// }) {}

	// return nil
}
