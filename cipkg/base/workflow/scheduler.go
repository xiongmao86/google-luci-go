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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"go.chromium.org/luci/cipkg/base/actions"
	"go.chromium.org/luci/cipkg/core"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/logging"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
)

type executionState uint8

const (
	stateUnknown executionState = iota
	stateWaiting
	stateReady
	stateExecuting
	stateFinished
	stateFailed
	stateCanceled
)

type Execution struct {
	pkg     actions.Package
	pkgExec *PackageExecutor

	preExecFn    PreExecuteHook
	execFn       Executor
	buildTempDir string
}

func (e *Execution) Run(ctx context.Context) error {
	pkgs, err := e.pkgExec.Prepare(ctx, e.pkg, e.preExecFn)
	if err != nil {
		return err
	}
	if err := e.pkgExec.Execute(ctx, e.buildTempDir, e.execFn, pkgs); err != nil {
		return err
	}

	return nil
}

// ExecutionScheduler schedules package's execution.
// - Packages added to ExecutionScheduler directly are treated as root packages.
// Dependencies on other root packages are root dependencies.
// - Packages' execution states must be one of WAITING, READY, EXECUTING,
// FINISHED, FAILED, or CANCELED.
//  1. If any of root package's direct root dependencies is WAITING or READY,
//     it's WAITING them to be FINISHED.
//  2. If a root package's all direct root dependencies are FINISHED, it's
//     READY to be executed.
//  3. If a root package's EXECUTING succeeded, it's FINISHED, otherwise it's
//     FAILED.
//  4. If any of root package's direct root dependencies are FAILED or
//     CANCELED, its execution is CANCELED.
//
// TODO(fancl): ExecutionScheduler should be thread-safe but it's not. Fix it
// If we want to concurrently build packages.
type ExecutionScheduler struct {
	rootPkgs map[string]actions.Package

	directRootDepsCount   map[string]int
	directRootDepsReverse map[string][]string

	execStates     map[string]executionState
	nextReady      chan actions.Package
	executingCount atomic.Int32

	executed bool
}

func NewExecutionScheduler(pkgs []actions.Package) *ExecutionScheduler {
	p := &ExecutionScheduler{
		rootPkgs: make(map[string]actions.Package),

		directRootDepsCount:   make(map[string]int),
		directRootDepsReverse: make(map[string][]string),

		nextReady: make(chan actions.Package, len(pkgs)),
	}

	for _, pkg := range pkgs {
		p.addRootPkgRecursive(pkg)
		p.rootPkgs[pkg.DerivationID] = pkg
		p.execStates[pkg.DerivationID] = stateWaiting
	}

	for _, pkg := range pkgs {
		p.initDirectRootDeps(stringset.New(5), pkg)
	}

	for _, pkg := range pkgs {
		if p.directRootDepsCount[pkg.DerivationID] == 0 {
			p.execStates[pkg.DerivationID] = stateReady
			p.nextReady <- pkg
		}
	}

	return p
}

func (p *ExecutionScheduler) addRootPkgRecursive(pkg actions.Package) {
	if _, ok := p.rootPkgs[pkg.DerivationID]; ok {
		return
	}

	if pkg.Action.Metadata.GetLuciexe().GetRootStepName() != "" {
		p.rootPkgs[pkg.DerivationID] = pkg
	}

	for _, dep := range pkg.RuntimeDependencies {
		p.addRootPkgRecursive(dep)
	}
	for _, dep := range pkg.BuildDependencies {
		p.addRootPkgRecursive(dep)
	}
}

func (p *ExecutionScheduler) initDirectRootDeps(added stringset.Set, pkg actions.Package) int {
	cnt := 0

	f := func(deps []actions.Package) {
		for _, dep := range deps {
			if added.Has(dep.DerivationID) {
				continue
			}

			if _, ok := p.rootPkgs[dep.DerivationID]; ok {
				cnt += 1
				added.Add(dep.DerivationID)
				p.directRootDepsReverse[dep.DerivationID] = append(p.directRootDepsReverse[dep.DerivationID], pkg.DerivationID)
			} else {
				cnt += p.initDirectRootDeps(added, dep)
			}
		}
	}

	f(pkg.RuntimeDependencies)
	f(pkg.BuildDependencies)

	p.directRootDepsCount[pkg.DerivationID] = cnt
	return cnt
}

func (p *ExecutionScheduler) updateState(id string, next executionState) {
	cur := p.execStates[id]

	// Sanity checks
	switch cur {
	case stateWaiting:
		switch next {
		case stateReady:
		default:
			panic(fmt.Sprintf("invalid state transition: %s -> %s", cur, next))
		}
	case stateReady:
		switch next {
		case stateExecuting, stateCanceled:
		default:
			panic(fmt.Sprintf("invalid state transition: %s -> %s", cur, next))
		}
	case stateExecuting:
		switch next {
		case stateFinished, stateFailed:
		default:
			panic(fmt.Sprintf("invalid state transition: %s -> %s", cur, next))
		}
	case stateFinished, stateFailed, stateCanceled:
		panic(fmt.Sprintf("invalid state transition: %s -> %s", cur, next))
	default:
		panic(fmt.Sprintf("invalid state: %s", cur))
	}

	p.execStates[id] = next
}

func (p *ExecutionScheduler) Next(ctx context.Context, f func(pkg actions.Package) error) bool {
	pkg, ok := <-p.nextReady
	if !ok {
		return false
	}
	p.executingCount.Add(1)
	defer p.executingCount.Add(-1)

	p.execStates[pkg.DerivationID] = stateExecuting

	if err := f(pkg); err == nil {
		p.execStates[pkg.DerivationID] = stateFinished
		for _, rdep := range p.directRootDepsReverse[pkg.DerivationID] {
			p.directRootDepsCount[rdep] -= 1
			if p.directRootDepsCount[rdep] == 0 {
				p.execStates[rdep] = stateReady
				p.nextReady <- p.rootPkgs[rdep]
			}
		}
	} else {
		logging.Warningf(ctx, "failed to execute root package: %s", err)
		p.execStates[pkg.DerivationID] = stateFailed
	}

	// Check if this is last one and we don't have more packages ready.
	if p.executingCount.Load() == 1 && len(p.nextReady) == 0 {
		close(p.nextReady)

		for id, s := range p.execStates {
			switch s {
			case stateWaiting:
				logging.Warningf(ctx, "cancle execution of root package: %s", id)
				p.execStates[id] = stateCanceled
			case stateFinished, stateFailed:
				// done
			default: // stateUnknown, stateReady
				panic("impossible")
			}
		}
	}
	return true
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
}

func NewPackageExecutor() *PackageExecutor {
	return &PackageExecutor{
		refs: make(map[string]actions.Package),
	}
}

// Add adds a package and all its dependencies to the execution plan. If
// preExecFn is not empty, it will be executed to possibly make the package
// available before execution.
func (e *PackageExecutor) Prepare(ctx context.Context, pkg actions.Package, preExecFn PreExecuteHook) ([]actions.Package, error) {
	if _, ok := e.refs[pkg.DerivationID]; ok {
		return []actions.Package{}, nil
	}

	var newPkgs []actions.Package

	// Prepare runtime dependencies in any case.
	for _, d := range pkg.RuntimeDependencies {
		pkgs, err := e.Prepare(ctx, d, preExecFn)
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

			// Add the package again without PreExecuteHook. If preExecFn makes the
			// package available, IncRef will success. Otherwise because there is no
			// preExecFn provided, we will build the package.
			return e.Prepare(ctx, pkg, nil)
		}

		for _, d := range pkg.BuildDependencies {
			pkgs, err := e.Prepare(ctx, d, preExecFn)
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

// Execute executes packages' derivations added to the plan and all their
// dependencies. All packages will be dereferenced after the build. Leave
// it to the user to decide those of which packages will be used at the
// runtime.
// There may be a chance that a package is removed during the short amount of
// time. But since IncRef will update the last accessed timestamp, cleaning up
// with any reasonable time window (e.g. 1 hour) is highly unlikely to remove
// packages just dereferenced and may be IncRef within seconds. And even if it's
// happened, the caller can retry the process.
func (e *PackageExecutor) Execute(ctx context.Context, tempDir string, execFn Executor, newPkgs []actions.Package) error {
	for _, pkg := range newPkgs {
		if err := pkg.Handler.Build(func() error {
			if err := dumpProto(pkg.Action, pkg.Handler.LoggingDirectory(), "action.pb"); err != nil {
				return err
			}
			if err := dumpProto(pkg.Derivation, pkg.Handler.LoggingDirectory(), "derivation.pb"); err != nil {
				return err
			}

			logging.Infof(ctx, "build package %s", pkg.DerivationID)
			d, err := os.MkdirTemp(tempDir, fmt.Sprintf("%s-", pkg.DerivationID))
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
			if err := execFn(ctx, cfg, pkg.Derivation); err != nil {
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

// Release releases all packages referenced by the build plan.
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
