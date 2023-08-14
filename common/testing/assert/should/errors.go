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

package should

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/google/go-cmp/cmp/cmpopts"
	"go.chromium.org/luci/common/testing/assert/comparisons"
	"go.chromium.org/luci/common/testing/assert/results"
)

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
func ErrLike(stringOrError any) comparisons.Comparison[error] {
	cmpName := "should.ErrLike"

	switch expected := stringOrError.(type) {
	case nil:
		return func(actual error) *results.Result {
			if actual == nil {
				return nil
			}
			return results.NewResult(cmpName, nil).Because("Error was non-nil").Actual(actual)
		}

	case string:
		return func(actual error) *results.Result {
			actualErrStr := actual.Error()
			if strings.Contains(actualErrStr, expected) {
				return nil
			}
			return results.NewResult(cmpName, reflect.TypeOf(expected)).
				Because("`actual.Error()` is missing substring.").
				Actual(actualErrStr).
				AddValue("Substring", expected)
		}

	case error:
		return func(actual error) *results.Result {
			if errors.Is(actual, expected) {
				return nil
			}
			return results.NewResult(cmpName, reflect.TypeOf(&expected).Elem()).
				Because("Actual does not contain the expected error.").
				SetDiff(actual, expected, cmpopts.EquateErrors())
		}
	}

	panic(fmt.Errorf("should.ErrLike: got `%T`, not `nil`, `string`, or `error`", stringOrError))
}
