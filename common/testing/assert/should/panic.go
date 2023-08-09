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
	"fmt"
	"strings"

	"go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/result"
)

func Panic(fn func()) (ret *result.Failure) {
	defer func() {
		if thing := recover(); thing == nil {
			ret = &result.Failure{
				Comparison:     "should.Panic",
				SuppressActual: true,
			}
		}
	}()

	fn()
	return
}

func PanicLike(stringOrError any) assert.Comparison[func()] {
	cmpName := "should.PanicLike"

	return func(fn func()) (ret *result.Failure) {
		defer func() {
			thing := recover()
			if thing == nil {
				ret = &result.Failure{
					Comparison:     cmpName,
					SuppressActual: true,
				}
			} else if err, ok := thing.(error); ok {
				if ret = ErrLike(stringOrError)(err); ret != nil {
					ret.Comparison = cmpName
					if ret.Actual == "" {
						ret.Actual = fmt.Sprintf("%#v", err)
					}
				}
			} else if str, ok := thing.(string); ok {
				if target, ok := stringOrError.(string); ok {
					if !strings.Contains(str, target) {
						ret = &result.Failure{
							Comparison: cmpName,
							Because:    "Actual is missing substring.",
							Actual:     fmt.Sprintf("%q", str),
							Expected:   target,
						}
					}
				} else {
					ret = &result.Failure{
						Comparison: cmpName,
						Because:    "Actual panic value was a string, but `expected` is not a string.",
						Actual:     fmt.Sprintf("%q", str),
						Expected:   stringOrError,
					}
				}

			} else {
				ret = &result.Failure{
					Comparison: cmpName,
					Because:    "Recovered data was not nil, `error` or `string`",
					Actual:     fmt.Sprintf("%#v (type %T)", thing, thing),
				}
			}
		}()

		fn()
		return
	}
}
