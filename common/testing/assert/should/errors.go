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
	"strings"

	"go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/result"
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
func ErrLike(stringOrError any) assert.Comparison[error] {
	cmpName := "should.ErrLike"

	switch target := stringOrError.(type) {
	case nil:
		return func(actual error) *result.Failure {
			if actual == nil {
				return nil
			}
			return &result.Failure{
				Comparison: cmpName,
				Because:    "Error was non-nil",
			}
		}

	case string:
		return func(actual error) *result.Failure {
			actualErrStr := actual.Error()
			if strings.Contains(actualErrStr, target) {
				return nil
			}
			return &result.Failure{
				Comparison: cmpName,
				Because:    "Actual is missing substring.",
				Actual:     fmt.Sprintf("%q", actualErrStr),
				Expected:   target,
			}
		}

	case error:
		return func(actual error) *result.Failure {
			if errors.Is(actual, target) {
				return nil
			}
			return &result.Failure{
				Comparison: cmpName,
				Because:    "Actual does not contain the target error.",
				Expected:   target,
			}
		}
	}

	panic(fmt.Sprintf("should.ErrLike: got %T, not `nil`, `string`, or `error`", stringOrError))
}
