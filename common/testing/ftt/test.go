package convey

import (
	"errors"
	"strings"
	"testing"
)

type TOrTest interface {
	Helper()
	Fatal(args ...any)
	Error(args ...any)
}

type Test struct {
	state *state

	executionState executionState

	// target is the path of That (or Immediately) `name` arguments that this Test
	// is hunting for.
	target []string

	// targetIdx is the currently found item in target. If this == len(target) it
	// means that we found the target That and are currently executing its
	// callback.
	targetIdx int // counts 0->len(target)

	// found accumulates all the found `name` arguments for a given targetIdx.
	//
	// This is used to help the error report when the user has non-deterministic
	// That `name`s and a non-leaf That callback completes without
	// incrementing targetIdx.
	found []string

	*testing.T
}

// Parallel panics when called.
//
// Use `That` instead.
func (*Test) Parallel() {
	panic(errors.New("do not use t.Parallel(), use t.That() instead."))
}

// Run panics when called.
//
// Use `That` or `Immediately` instead.
func (*Test) Run() {
	panic(errors.New("do not use t.Run(), use t.That() or t.Immediately() instead."))
}

type executionState byte

const (
	// hunting indicates that we are currently progressing from the top of rootCb
	// down towards `t.target`.
	//
	// In this mode, That statements should be no-ops unless they are the next
	// token in `t.target`, in which case we directly execute their callback.
	//
	// We exit the hunting state when we either:
	//   * find the leaf -> executingLeaf
	//   * fail to find the leaf -> unwinding
	hunting executionState = iota

	// executingLeaf means that we are currently running t.target.
	//
	// In this mode, That statements enqueue new subtests.
	//
	// We exit the executingLeaf state when we finish the current leaf function,
	// and we transition to unwinding.
	executingLeaf

	// unwinding means that we either finished executing the leaf, or we
	// determined that the target is unfindable.
	//
	// In this mode, That statements are no-ops.
	//
	// This state is terminal.
	unwinding
)

func (t *Test) suiteImpl(name string, cb func(*Test), parallel bool) {
	if cb == nil {
		return
	}

	t.Helper()

	switch t.executionState {
	case unwinding:
		// the current call is a sibling suite of one that we executed already while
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
						t.tErrorf("Failed to find %q/That(%q) - found %s",
							t.state.rootName+"/"+strings.Join(t.target[:observedIdx+1], "/"), t.target[observedIdx+1], t.found)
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
			t.tFatalf("Found duplicate test suite %q/That(%q)", strings.Join(t.target, "/"), name)
		}

		t.T.Run(name, func(got *testing.T) {
			if parallel {
				got.Parallel()
			}

			if t.state.testBuffer != nil {
				defer t.state.testBuffer.handleFatalPanic()
			}

			t := &Test{
				state:          t.state,
				target:         subTarget,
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
					t.tErrorf("Failed to find %q/convey.That(%q) - found %s", t.state.rootName, t.target[0], t.found)
				}
			}()

			t.state.rootCb(t)
		})
	}
}

// That runs `cb` as a parallel sub-test which executes all functions from
// TestRoot to this callsite, followed by `cb`.
func (t *Test) That(name string, cb func(*Test)) {
	t.suiteImpl(name, cb, true)
}

// Immediately runs `cb` as a serial sub-test which executes all functions from
// TestRoot to this callsite, followed by `cb`.
func (t *Test) Immediately(name string, cb func(*Test)) {
	t.suiteImpl(name, cb, false)
}

func (t *Test) tError(args ...any) {
	t.Helper()
	if t.state.testBuffer == nil {
		t.Error(args...)
		return
	}
	t.state.testBuffer.Error(args...)
}

func (t *Test) tErrorf(format string, args ...any) {
	t.Helper()
	if t.state.testBuffer == nil {
		t.Errorf(format, args...)
		return
	}
	t.state.testBuffer.Errorf(format, args...)
}

func (t *Test) tFatal(args ...any) {
	t.Helper()
	if t.state.testBuffer == nil {
		t.Fatal(args...)
		return
	}
	t.state.testBuffer.Fatal(args...)
}

func (t *Test) tFatalf(format string, args ...any) {
	t.Helper()
	if t.state.testBuffer == nil {
		t.Fatalf(format, args...)
		return
	}
	t.state.testBuffer.Fatalf(format, args...)
}
