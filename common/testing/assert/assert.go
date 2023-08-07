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

// Package assert implements a typesafe, extensible, assertion library for
// Go.
//
// # Why have an assertion library at all?
//
// While it is recommended to use 'stdlib style' for Go tests, we have found
// them to be lacking in the following ways:
//
//  1. Writing good error messages is difficult; when an assertion fails,
//     the error message needs to indicate why. As the error messages get more
//     complex, you may be tempted to write helpers... at which point you've
//     built an assertion library.
//  2. If you refuse to put the helpers in a library, you now have one custom
//     library per package, which is worse.
//  3. If you ignore the problem, you may be tempted to write shorter error
//     messages, at which point test failures become more cumbersome to debug.
//
// So, for our applications, we've found them to be helpful tools to write high
// quality tests. This library is NOT a requirement, but a tool. If it gets in
// the way, don't use it (or, perhaps better, improve it).
//
// # Why not X?
//
// At the time of writing, Go generics were relatively new, and no assertion
// libraries had adopted them in a meaningful way to make compilers do the
// legwork to make sure all the types lined up correctly when possible.
//
// One of the really bad things about early assertion libraries was that they
// were almost always forced to use `interface{}` (a.k.a. `any`) for inputs, and
// extensive amounts of "reflect" based code.
//
// This made the APIs of such assertion libraries more difficult to grok for
// readers, and meant that a large class of assertion failures only showed up at
// runtime, which was unfortunate.
//
// # Why now, and why this style?
//
// At the time this library was written, our codebase had a large amount of testing
// code written with `github.com/smartystreets/goconvey/convey` which is a "BDD
// style" testing framework (sort of). We liked the assertion syntax well enough
// to emulate it here; in that framework assertions look like:
//
//	So(actualValue, ShouldResemble, expectedValue)
//	So(somePointer, ShouldBeNil)
//	So(aString, ShouldBeOneOf, "a", "b", "c")
//
// However, this framework had the problem that it heavily relied on `any` in
// its type signatures (w/ correspondingly involved runtime type checking code),
// and also in order to use these assertions you had to also use the
// controversial "Convey" suite syntax (see the sister library `ftt` adjacent
// to `assert`, which is conceptually similar).
//
// This library is a way for us to provide high quality assertion replacements
// for the So assertions of goconvey.
package assert

import (
	"go.chromium.org/luci/common/testing/assert/result"
)

// TB is a minimal subset of `testing.TB` so we can avoid the "testing" import.
type TB interface {
	Helper()
	Log(...any)
	Fail()
	FailNow()
}

// Comparison is the function that Assert/Check use to evaluate the `actual`
// value.
//
// Frequently, Comparison implementations may be returned as a closure over an
// expected value, such as:
//
//	Assert(someVariable, shouldEqual(100))
//
// But they may also be implemented directly, such as:
//
//	Assert(aPointer, shouldBeNil)
//
// Where possible, Comparison implementations should make use of the generic
// Actual argument in order to sensibly constrain the type of inputs which can
// be checked.
type Comparison[Actual any] func(Actual) *result.Failure

// Assert compares `actual` using `compare`, which is typically a closure over some
// expected value.
//
// If `comparison` returns a non-nil AssertionResult, this logs the error and
// calls t.FailNow().
func Assert[Actual any](t TB, actual Actual, compare Comparison[Actual]) {
	t.Helper()
	if result := compare(actual); result != nil {
		for _, line := range result.Render(actual) {
			t.Log(line)
		}
		t.FailNow()
	}
}

// Check compares `actual` using `compare`, which is typically a closure over some
// expected value.
//
// If `comparison` returns a non-nil AssertionResult, this logs the error and
// calls t.Fail(), returning true iff the comparison was successful.
func Check[Actual any](t TB, actual Actual, compare Comparison[Actual]) bool {
	t.Helper()
	if result := compare(actual); result != nil {
		for _, line := range result.Render(actual) {
			t.Log(line)
		}
		t.Fail()
		return false
	}
	return true
}
