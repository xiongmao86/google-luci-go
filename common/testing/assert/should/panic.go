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
	"strings"

	"go.chromium.org/luci/common/testing/assert/result"
)

func Panic(fn func()) (ret *result.Result) {
	defer func() {
		if thing := recover(); thing == nil {
			ret = result.New("should.Panic")
		}
	}()

	fn()
	return
}

func PanicLike(stringOrError any) result.Comparison[func()] {
	cmpName := "should.PanicLike"

	return func(fn func()) (ret *result.Result) {
		defer func() {
			thing := recover()
			if thing == nil {
				ret = result.New(cmpName)
			} else if err, ok := thing.(error); ok {
				if ret = ErrLike(stringOrError)(err); ret != nil {
					ret.ResetName(cmpName).Actual(err)
				}
			} else if str, ok := thing.(string); ok {
				if target, ok := stringOrError.(string); ok {
					if !strings.Contains(str, target) {
						ret = result.New(cmpName).
							Because("Actual is missing substring.").
							Actual(str).
							Expected(target)
					}
				} else {
					ret = result.New(cmpName).
						Because("Actual panic value was a string, but `expected` is not a string.").
						Actual(str).
						Expected(target)
				}

			} else {
				ret = result.New(cmpName).
					Because("Recovered data was not nil, `error` or `string`").
					Actualf("%#v (type %T)", thing, thing)
			}
		}()

		fn()
		return
	}
}
