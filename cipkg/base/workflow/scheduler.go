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
	"fmt"
	"sync/atomic"
	"time"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/logging"

	"go.chromium.org/luci/cipkg/base/actions"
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

func (s executionState) String() string {
	switch s {
	case stateWaiting:
		return "WAITING"
	case stateReady:
		return "READY"
	case stateExecuting:
		return "EXECUTING"
	case stateFinished:
		return "FINISHED"
	case stateFailed:
		return "FAILED"
	case stateCanceled:
		return "CANCELED"
	default:
		return "UNKONWN"
	}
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
}

func NewExecutionScheduler(pkgs []actions.Package) *ExecutionScheduler {
	s := &ExecutionScheduler{
		rootPkgs: make(map[string]actions.Package),

		directRootDepsCount:   make(map[string]int),
		directRootDepsReverse: make(map[string][]string),

		execStates: make(map[string]executionState),
		nextReady:  make(chan actions.Package, len(pkgs)),
	}

	for _, pkg := range pkgs {
		s.addRootPkgRecursive(pkg)
		s.rootPkgs[pkg.DerivationID] = pkg
	}

	for id, pkg := range s.rootPkgs {
		s.initDirectRootDeps(id, stringset.New(5), pkg)
	}

	for id, pkg := range s.rootPkgs {
		s.updateState(id, stateWaiting)
		if s.directRootDepsCount[id] == 0 {
			s.updateState(id, stateReady)
			s.nextReady <- pkg
		}
	}

	return s
}

func (s *ExecutionScheduler) addRootPkgRecursive(pkg actions.Package) {
	if _, ok := s.rootPkgs[pkg.DerivationID]; ok {
		return
	}

	if pkg.Action.Metadata.GetLuciexe().GetRootStepName() != "" {
		s.rootPkgs[pkg.DerivationID] = pkg
	}

	for _, dep := range pkg.RuntimeDependencies {
		s.addRootPkgRecursive(dep)
	}
	for _, dep := range pkg.BuildDependencies {
		s.addRootPkgRecursive(dep)
	}
}

// initDirectRootDeps counts all unique, direct root dependencies.
func (s *ExecutionScheduler) initDirectRootDeps(rootID string, added stringset.Set, pkg actions.Package) int {
	cnt := 0

	f := func(deps []actions.Package) {
		for _, dep := range deps {
			if added.Has(dep.DerivationID) {
				continue
			}
			added.Add(dep.DerivationID)

			if _, ok := s.rootPkgs[dep.DerivationID]; ok {
				cnt += 1
				s.directRootDepsReverse[dep.DerivationID] = append(s.directRootDepsReverse[dep.DerivationID], rootID)
			} else {
				cnt += s.initDirectRootDeps(rootID, added, dep)
			}
		}
	}

	f(pkg.RuntimeDependencies)
	f(pkg.BuildDependencies)

	s.directRootDepsCount[pkg.DerivationID] = cnt
	return cnt
}

func (s *ExecutionScheduler) updateState(id string, next executionState) {
	cur := s.execStates[id]

	// Sanity checks
	switch cur {
	case stateUnknown:
		switch next {
		case stateWaiting:
		default:
			panic(fmt.Sprintf("invalid state transition: %s -> %s", cur, next))
		}
	case stateWaiting:
		switch next {
		case stateReady, stateCanceled:
		default:
			panic(fmt.Sprintf("invalid state transition: %s -> %s", cur, next))
		}
	case stateReady:
		switch next {
		case stateExecuting:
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

	s.execStates[id] = next
}

func (s *ExecutionScheduler) Next(ctx context.Context) (actions.Package, bool) {
	for {
		if len(s.nextReady) == 0 {
			if s.executingCount.Load() != 0 {
				clock.Sleep(ctx, time.Second)
				continue
			}

			// No executing and ready. Cleanup.
			if s.executingCount.Load() == 0 && len(s.nextReady) == 0 {
				close(s.nextReady)

				for id, state := range s.execStates {
					switch state {
					case stateWaiting:
						logging.Warningf(ctx, "cancle execution of root package: %s", id)
						s.updateState(id, stateCanceled)
					case stateFinished, stateFailed:
						// done
					default: // stateUnknown, stateReady
						panic("impossible")
					}
				}
				return actions.Package{}, false
			}
		}

		s.executingCount.Add(1)
		select {
		case pkg, ok := <-s.nextReady:
			if !ok {
				return actions.Package{}, false
			}
			s.updateState(pkg.DerivationID, stateExecuting)
			return pkg, true
		default:
			s.executingCount.Add(-1)
		}
	}
}

func (s *ExecutionScheduler) Done(ctx context.Context, id string, err error) {
	defer s.executingCount.Add(-1)

	if err == nil {
		s.updateState(id, stateFinished)
		for _, rdep := range s.directRootDepsReverse[id] {
			s.directRootDepsCount[rdep] -= 1
			if s.directRootDepsCount[rdep] == 0 {
				s.updateState(rdep, stateReady)
				s.nextReady <- s.rootPkgs[rdep]
			}
		}
	} else {
		logging.Warningf(ctx, "failed to execute root package: %s", err)
		s.updateState(id, stateFailed)
	}
}
