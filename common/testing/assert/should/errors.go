// Copyright 2024 The LUCI Authors.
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

package should

import (
	"errors"
	"fmt"
	"strings"

	"github.com/google/go-cmp/cmp/cmpopts"

	"go.chromium.org/luci/common/testing/assert/comparison"
)

// ErrLikeString returns failure precisely when our wonderful error is non-nil
// and stringifies to something containing the substring, when given a
// non-empty substring.
//
// When the substring argument is empty, ErrLikeString always returns failure
// because the empty string is a subset of every string and you probably made a
// mistake.
//
// I considered making the empty string equivalent to checking whether the
// error is nil, but I decided against it on the grounds that it might conceal
// bugs. Let me know whether I made the right call.
func ErrLikeString(substring string) comparison.Func[error] {
	const cmpName = "should.ErrLikeString"
	if substring == "" {
		return func(error) *comparison.Failure {
			return comparison.NewFailureBuilder(cmpName).
				Because(`"" is a substring of every string. Rejecting tautological test.`).
				Failure
		}
	}
	return func(actual error) *comparison.Failure {
		if actual == nil {
			return comparison.NewFailureBuilder(cmpName).
				Because("actual is nil and therefore doesn't contain any non-empty substrings").
				Expected(substring).
				Failure
		}
		a := actual.Error()
		if strings.Contains(a, substring) {
			return nil
		}
		return comparison.NewFailureBuilder(cmpName).
			Because("`actual.Error()` is missing substring.").
			Actual(a).
			AddFindingf("Substring", substring).
			Failure
	}
}

// ErrLikeError checks whether your error errors.Is another error. Error.
func ErrLikeError(target error) comparison.Func[error] {
	const cmpName = "ErrLikeError"
	return func(actual error) *comparison.Failure {
		switch {
		case target == nil && actual == nil:
			return nil
		case target != nil && actual == nil:
			return comparison.NewFailureBuilder(cmpName, target).
				Because("Actual is nil but target is not").
				Expected(target).
				Failure
		case target == nil && actual != nil:
			return comparison.NewFailureBuilder(cmpName).
				Because("Actual is not nil").
				Actual(actual).
				Failure
		}
		if errors.Is(actual, target) {
			return nil
		}
		return comparison.NewFailureBuilder(cmpName, target).
			Because("Actual does not contain the expected error.").
			SmartCmpDiff(actual, target, cmpopts.EquateErrors()).
			Failure
	}
}

// ErrLike returns a Comparison[error] which will check that `actual` is:
//
//   - `nil`, if `stringOrError` is nil.
//   - errors.Is(actual, stringOrError) if `stringOrError` is `error`.
//   - strings.Contains(actual.Error(), stringOrError) if `stringOrError` is
//     `string.
//
// # Examples
//
//	err := funcReturnsErr()
//	Assert(t, err, should.ErrLike("bad value"))  // strings.Contains
//	Assert(t, err, should.ErrLike(ErrBadValue))  // errors.Is
//	Assert(t, err, should.ErrLike(nil))          // err == nil
func ErrLike(stringOrError any) comparison.Func[error] {
	switch expected := stringOrError.(type) {
	case nil:
		return ErrLikeError(nil)
	case string:
		return ErrLikeString(expected)
	case error:
		return ErrLikeError(expected)
	}
	panic(fmt.Errorf("should.ErrLike: got `%T`, not `nil`, `string`, or `error`", stringOrError))
}
