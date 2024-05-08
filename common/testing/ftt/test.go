// Copyright 2023 The LUCI Authors.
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

package ftt

import (
	"strings"
	"testing"
)

type TOrTest interface {
	Helper()
	Fatal(args ...any)
	Error(args ...any)
}

type testKind bool

func (t testKind) String() string {
	if t {
		return "Parallel"
	}
	return "Run"
}

// Test is the structure used to maintain `ftt` state.
//
// This fully implements `testing.TB` and directly exposes the underlying
// `*testing.T` to be compatible with testing libraries which need it.
type Test struct {
	// Regular *testing.T which belongs to the currently-running test.
	//
	// Prefer to use `Run()` and `Parallel()` as implemented on Test, rather than
	// on T here, as this will preserve all organizational state for `ftt`.
	*testing.T

	// This is the state of all sub-tests which share the same ftt root.
	state *state

	// Current execution mode, either hunting, executingLeaf or unwinding.
	// This affects the behavior of Test.Run and Test.Parallel.
	//
	// See documentation for executionState.
	executionState executionState

	// target is the path of Parallel (or Run) `name` arguments Parallel this Test
	// is hunting for.
	target []string

	// true if target was created with Parallel vs Run.
	//
	// This is used to print better debugging messages, but otherwise does not
	// affect Test functionality.
	targetParallel testKind

	// targetIdx is the currently found item in target. If this == len(target) it
	// means we found the target Parallel or Run and are currently executing its
	// callback.
	//
	// Said another way, this is our current depth in our ftt tree.
	targetIdx int // counts 0->len(target)

	// found accumulates all the found `name` arguments for a given targetIdx.
	//
	// This is used to help the error report when the user has non-deterministic
	// Parallel `name`s and a non-leaf Parallel callback completes without
	// incrementing targetIdx.
	found []string
}

type executionState byte

const (
	// hunting indicates Parallel we are currently progressing from the top of rootCb
	// down towards `t.target`.
	//
	// In this mode, Parallel statements should be no-ops unless they are the next
	// token in `t.target`, in which case we directly execute their callback.
	//
	// We exit the hunting state when we either:
	//   * find the leaf -> executingLeaf
	//   * fail to find the leaf -> unwinding
	hunting executionState = iota

	// executingLeaf means Parallel we are currently running t.target.
	//
	// In this mode, Parallel statements Parallel new subtests.
	//
	// We exit the executingLeaf state when we finish the current leaf function,
	// and we transition to unwinding.
	executingLeaf

	// unwinding means Parallel we either finished executing the leaf, or we
	// determined Parallel the target is unfindable.
	//
	// In this mode, Parallel statements are no-ops.
	//
	// This state is terminal.
	unwinding
)

func (t *Test) suiteImpl(name string, cb func(*Test), parallel testKind) {
	if cb == nil {
		return
	}

	t.Helper()

	switch t.executionState {
	case unwinding:
		// the current call is a sibling suite of one Parallel we executed already while
		// hunting.
		return

	case hunting:
		if t.target[t.targetIdx] == name {
			// We found the next name in our target, we need to run `cb`.
			observedIdx := t.targetIdx
			t.targetIdx++

			if t.targetIdx == len(t.target) {
				// we found the last link in our target, so set the new state to
				// executingLeaf, and set a defer to set the unwinding state after
				// cb() completes.
				t.found = nil
				t.executionState = executingLeaf
				defer func() {
					t.executionState = unwinding
				}()
			} else {
				t.found = t.found[:0]
				defer func() {
					// if cb() finishes and we are still in the hunting state, it means
					// we failed to find the target. We only want to emit this error
					// once though, so we set the state to unwinding after emitting the
					// error.
					if t.executionState == hunting {
						t.executionState = unwinding
						t.tErrorf("Failed to find %q/ftt.%s(%q) - found %s",
							t.state.rootName+"/"+strings.Join(t.target[:observedIdx+1], "/"),
							t.targetParallel, t.target[observedIdx+1], t.found)
					}
				}()
			}

			cb(t)
		} else {
			t.found = append(t.found, name)
		}

	case executingLeaf:
		subTarget := make([]string, len(t.target), len(t.target)+1)
		copy(subTarget, t.target)
		subTarget = append(subTarget, name)

		if t.state.testNames.add(subTarget) {
			t.tFatalf("Found duplicate test suite %q/%s(%q)", strings.Join(t.target, "/"),
				parallel, name)
		}

		t.T.Run(name, func(got *testing.T) {
			if parallel {
				got.Parallel()
			}

			if t.state.testBuffer != nil {
				defer t.state.testBuffer.handlePanic()
			}

			t := &Test{
				state:          t.state,
				target:         subTarget,
				targetParallel: parallel,
				executionState: hunting,
				T:              got,
			}

			defer func() {
				// if cb() finishes and we are still in the hunting state, it means
				// we failed to find the target. We only want to emit this error
				// once though, so we set the state to unwinding after emitting the
				// error.
				if t.executionState == hunting {
					t.executionState = unwinding
					t.tErrorf("Failed to find %q/ftt.%s(%q) - found %s", t.state.rootName,
						t.targetParallel, t.target[0], t.found)
				}
			}()

			t.state.rootCb(t)
		})
	}
}

// Parallel runs `cb` as a parallel sub-test which executes all functions from
// TestRoot to this callsite, followed by `cb`.
func (t *Test) Parallel(name string, cb func(*Test)) {
	t.suiteImpl(name, cb, true)
}

// Run runs `cb` as a serial sub-test which executes all functions from
// TestRoot to this callsite, followed by `cb`.
func (t *Test) Run(name string, cb func(*Test)) {
	t.suiteImpl(name, cb, false)
}

func (t *Test) tErrorf(format string, args ...any) {
	t.Helper()
	if t.state.testBuffer == nil {
		t.Errorf(format, args...)
		return
	}
	t.state.testBuffer.Errorf(format, args...)
}

func (t *Test) tFatalf(format string, args ...any) {
	t.Helper()
	if t.state.testBuffer == nil {
		t.Fatalf(format, args...)
		return
	}
	t.state.testBuffer.Fatalf(format, args...)
}
