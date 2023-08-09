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

// Package assert implements an extensible, assertion library for Go with
// minimal dependencies.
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
// Unfortunately, Go's type inference is still improving, and so we couldn't
// directly realize a compile time type-safe assertion library. This library is
// written with the assumption that one day Go's generics inference will allow
// `Comparison` and `Assert`/`Check` to be generic over `actual` to allow the
// compiler to do the first round of type checking, rather than the current
// reflection-based approach. See https://github.com/golang/go/issues/61712.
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
// However, this framework had the problem that assertion functions are
// difficult to document (since their signature is always
// `func(any, ...any) string`), had an extra implementation burden for
// implementing custom checkers (every implementation, even small helpers inside
// of a test package, had to do type-casting on the expected arguments).
//
// Further, the return type of `string` is also dissatisfyingly untyped.
//
// For goconvey assertions, you also had to also use the controversial "Convey"
// suite syntax (see the sister library `ftt` adjacent to `assert`, which
// is conceptually similar). This library has no such restriction.
//
// This library is a way for us to provide high quality assertion replacements
// for the So assertions of goconvey.
package assert

import (
	"fmt"
	"reflect"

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
//	Assert(t, someVariable, shouldEqual(100))
//
// But they may also be implemented directly, such as:
//
//	Assert(t, aPointer, shouldBeNil)
type Comparison[T any] func(actual T) *result.Failure

// Assert compares `actual` using `compare`, which is typically a closure over some
// expected value.
//
// If `comparison` returns a non-nil AssertionResult, this logs the error and
// calls t.FailNow().
func Assert[T any](t TB, actual any, compare Comparison[T]) {
	t.Helper()

	actualTyped, result := convertTo[T](actual)
	if result == nil {
		result = compare(actualTyped)
	}

	if result != nil {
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
func Check[T any](t TB, actual any, compare Comparison[T]) bool {
	t.Helper()

	actualTyped, result := convertTo[T](actual)
	if result == nil {
		result = compare(actualTyped)
	}

	if result != nil {
		for _, line := range result.Render(actual) {
			t.Log(line)
		}
		t.Fail()
		return false
	}
	return true
}

func convertTo[T any](actualAny any) (ret T, failure *result.Failure) {
	actualV := reflect.ValueOf(actualAny)

	// We do & and Elem to allow for `T` being an interface type.
	retT := reflect.TypeOf(&ret).Elem()

	if actualAny == nil && retT.Kind() == reflect.Interface {
		// just keep `ret` as the default, nil, interface value
		return
	}

	if actualV.CanConvert(retT) {
		// Go unfortunately allows int -> string "conversion", which is not what we
		// want here, so only allow *->string conversion when both actual and T are
		// stringy.
		if retT.Kind() != reflect.String || actualV.Kind() == reflect.String {
			// We do & and Elem() to make `ret` assignable.
			reflect.ValueOf(&ret).Elem().Set(actualV.Convert(retT))
			return
		}
	}

	failure = &result.Failure{
		Comparison:      "builtin.ShouldHaveType",
		ComparisonTypes: retT.Name(),
		SuppressActual:  true,
		Because:         fmt.Sprintf("Unable to convert `actual` (type %T) to %T.", actualAny, ret),
	}

	return
}
