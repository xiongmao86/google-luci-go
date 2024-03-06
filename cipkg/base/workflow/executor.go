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
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"

	"go.chromium.org/luci/common/exec"
	"go.chromium.org/luci/common/logging"

	"go.chromium.org/luci/cipkg/base/actions"
	"go.chromium.org/luci/cipkg/core"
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

// ExecutionPlan is the plan for packages to be built by running executor.
// It will ensure all packages' dependencies added into the plan and will
// become available in storage when the package is built.
// See also: Builder includes a standard workflow for using ExecutionPlan.
// TODO(fancl): ExecutionPlan should be thread-safe but it's not. Fix it If we
// want to concurrently build packages.
type PackageExecutor struct {
	// Refs are All available packages being referenced. After a package being
	// built, it will also be added to refs.
	refs map[string]actions.Package

	preExecFn PreExecuteHook
	execFn    Executor

	tempDir string
}

func NewPackageExecutor(tempDir string, preExecFn PreExecuteHook, execFn Executor) *PackageExecutor {
	if execFn == nil {
		execFn = Execute
	}
	return &PackageExecutor{
		refs: make(map[string]actions.Package),

		preExecFn: preExecFn,
		execFn:    execFn,

		tempDir: tempDir,
	}
}

// Prepare prepares a package and all its dependencies for execution. If
// preExecFn is not empty, it will be executed to possibly make the package
// available.
func (e *PackageExecutor) Prepare(ctx context.Context, pkg actions.Package) ([]actions.Package, error) {
	return e.prepare(ctx, pkg, e.preExecFn)
}

func (e *PackageExecutor) prepare(ctx context.Context, pkg actions.Package, preExecFn PreExecuteHook) ([]actions.Package, error) {
	if _, ok := e.refs[pkg.DerivationID]; ok {
		return []actions.Package{}, nil
	}

	var newPkgs []actions.Package

	// Prepare runtime dependencies in any case.
	for _, d := range pkg.RuntimeDependencies {
		pkgs, err := e.prepare(ctx, d, preExecFn)
		if err != nil {
			return nil, err
		}
		newPkgs = append(newPkgs, pkgs...)
	}

	switch err := pkg.Handler.IncRef(); {
	case errors.Is(err, core.ErrPackageNotExist):
		if preExecFn != nil {
			if err := preExecFn(ctx, pkg); err != nil {
				return nil, fmt.Errorf("failed to run preExecute hook for the package: %s: %w", pkg.DerivationID, err)
			}

			// Prepare the package again without PreExecuteHook. If preExecFn makes
			// the package available, IncRef will success. Otherwise because there is
			// no preExecFn provided, we will execute the derivation.
			return e.prepare(ctx, pkg, nil)
		}

		for _, d := range pkg.BuildDependencies {
			pkgs, err := e.prepare(ctx, d, preExecFn)
			if err != nil {
				return nil, err
			}
			newPkgs = append(newPkgs, pkgs...)
		}
		newPkgs = append(newPkgs, pkg)
		return newPkgs, nil
	case err == nil:
		e.refs[pkg.DerivationID] = pkg
		return []actions.Package{}, nil
	default:
		return nil, err
	}
}

// Execute executes packages' derivations and all their dependencies.
func (e *PackageExecutor) Execute(ctx context.Context, newPkgs []actions.Package) error {
	for _, pkg := range newPkgs {
		// Skip if we have referenced the package.
		if _, ok := e.refs[pkg.DerivationID]; ok {
			continue
		}

		if err := pkg.Handler.Build(func() error {
			if err := dumpProto(pkg.Action, pkg.Handler.LoggingDirectory(), "action.pb"); err != nil {
				return err
			}
			if err := dumpProto(pkg.Derivation, pkg.Handler.LoggingDirectory(), "derivation.pb"); err != nil {
				return err
			}

			logging.Infof(ctx, "build package %s", pkg.DerivationID)
			d, err := os.MkdirTemp(e.tempDir, fmt.Sprintf("%s-", pkg.DerivationID))
			if err != nil {
				return err
			}

			var out strings.Builder
			cfg := &ExecutionConfig{
				OutputDir:  pkg.Handler.OutputDirectory(),
				WorkingDir: d,
				Stdout:     &out,
				Stderr:     &out,
			}
			if err := e.execFn(ctx, cfg, pkg.Derivation); err != nil {
				logging.Errorf(ctx, "\n%s\n", out.String())
				return err
			}
			logging.Debugf(ctx, "\n%s", out.String())
			return nil
		}); err != nil {
			return fmt.Errorf("failed to build package: %s: %w", pkg.DerivationID, err)
		}
		if err := pkg.Handler.IncRef(); err != nil {
			return fmt.Errorf("failed to reference the package: %s: %w", pkg.DerivationID, err)
		}
		e.refs[pkg.DerivationID] = pkg
	}

	return nil
}

// Release releases all packages referenced by the package executor.
func (e *PackageExecutor) Release() error {
	for id, pkg := range e.refs {
		if err := pkg.Handler.DecRef(); err != nil {
			return err
		}
		delete(e.refs, id)
	}
	return nil
}

func dumpProto(m protoreflect.ProtoMessage, dir, name string) error {
	if err := os.MkdirAll(dir, os.ModePerm); err != nil {
		return err
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := protojson.MarshalOptions{Multiline: true}.Marshal(m)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		return err
	}
	return nil
}
