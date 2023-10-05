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

package assertimpl

import (
	"fmt"
	"strings"
	"testing"
)

// FakeTB is a handy tool for testing Comparison/Assert implementations.
//
// Usage:
//
//	func TestMyComparison(t *testing.T) {
//	  ftb := NewFakeTB(t)
//	  Assert(ftb, "actual", myComparison("target"))
//	  ftb.MustBeWrongType()
//	  // OR:
//	  //    ftb.MustFailWithLines(
//	  //      "Because: something",
//	  //    )
//	  // OR:
//	  //    ftb.MustPass(
//	  //      "Because: something",
//	  //    )
//	  ...
//	}
type FakeTB interface {
	// These methods are the subset of testing.TB which
	// [go.chromium.org/luci/common/testing/assert] requires.
	Helper()
	Log(...any)
	Fail()
	FailNow()

	// Lines is all lines which have been recorded using `Log` since the last
	// Reset().
	Lines() []string

	// DidFail() returns true iff Fail() or FailNow() have been called since the
	// last Reset().
	DidFail() bool

	// Reset() clears the internal state of this FakeTB so it can be used again.
	Reset()

	// MustBeWrongType will assert (calling t.Errorf) that this FakeTB currently
	// holds the output of an assertion failure which failed due to a type
	// mismatch, such as in the following:
	//
	//     Assert(fakeTB, 100, func(actual string) *assertimpl.Result { ... })
	MustBeWrongType(from, to string)

	// MustFailWithLines will assert to see if this FakeTB currently holds a failed
	// assertion, and that each lineSubstrings entry shows up in at least one line
	// of logged output.
	MustFailWithLines(lineSubstrings ...string)

	// MustPass will assert (calling t.Errorf) that this FakeTB currently has no
	// recorded failure state.
	MustPass()
}

func NewFakeTB(t *testing.T) FakeTB {
	return &fakeTB{t: t}
}

type fakeTB struct {
	t      testing.TB
	lines  []string
	failed bool
}

func (f *fakeTB) Helper()  {}
func (f *fakeTB) Fail()    { f.failed = true }
func (f *fakeTB) FailNow() { f.failed = true }

func (f *fakeTB) Log(args ...any) {
	// removes non printable characters; go-cmp uses a randomized output which
	// sometimes includes non-breaking spaces to avoid programs relying on the
	// output being deterministic.
	//
	// We strip them here so we can have a hope of writing a test. If these tests
	// break due to cmp formatting changes, we will just update them.
	f.lines = append(f.lines, strings.Map(func(r rune) rune {
		if r == '\u00a0' {
			return ' '
		}
		return r
	}, fmt.Sprint(args...)))
}

// MustBeWrongType checks to see if fakeTB recorded an assertion which failed to
// convert a type from "from" to "to".
func (f *fakeTB) MustBeWrongType(from, to string) {
	f.t.Helper()
	if !f.failed {
		f.t.Errorf("FakeTB did not record t.Fail()")
	} else if numLines := len(f.lines); numLines != 2 {
		f.t.Errorf("Expected 2 error lines, got %d - %v", numLines, f.lines)
	} else {
		f.MustFailWithLines(
			fmt.Sprintf("builtin.LosslessConvertTo[%s]", to),
			fmt.Sprintf("Unable to convert `%s`", from),
		)
	}
}

func (f *fakeTB) MustFailWithLines(lineSubstrings ...string) {
	f.t.Helper()
	if !f.failed {
		f.t.Errorf("FakeTB did not record t.Fail()")
	} else {
		anyFail := false
		for _, substring := range lineSubstrings {
			found := false
			for _, line := range f.lines {
				if strings.Contains(line, substring) {
					found = true
					break
				}
			}
			if !found {
				anyFail = true
				f.t.Errorf("FakeTB.Lines did not contain %q", substring)
			}
		}
		if anyFail {
			f.dumpLines()
		}
	}
}

func (f *fakeTB) dumpLines() {
	f.t.Helper()
	for i, line := range f.lines {
		f.t.Errorf("FakeTB.Lines[%d] = %q", i, line)
	}
}

func (f *fakeTB) MustPass() {
	f.t.Helper()
	if f.failed {
		f.t.Error("FakeTB recorded t.Fail()")
		f.dumpLines()
	}
}

func (f *fakeTB) Lines() []string {
	return f.lines
}

func (f *fakeTB) DidFail() bool {
	return f.failed
}

func (f *fakeTB) Reset() {
	f.lines = nil
	f.failed = false
}
