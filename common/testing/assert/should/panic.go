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
	"reflect"
	"strings"

	"go.chromium.org/luci/common/testing/assert/comparisons"
	"go.chromium.org/luci/common/testing/assert/results"
)

func Panic(fn func()) (ret *results.Result) {
	defer func() {
		if thing := recover(); thing == nil {
			ret = results.NewResult("should.Panic")
		}
	}()

	fn()
	return
}

func PanicLike(stringOrError any) comparisons.Comparison[func()] {
	const cmpName = "should.PanicLike"
	expectType := reflect.TypeOf("")

	switch stringOrError.(type) {
	case string:
	case error:
		expectType = reflect.TypeOf((*error)(nil)).Elem()
	default:
		panic(fmt.Errorf("PanicLike expects a string or an error, got %T", stringOrError))
	}

	return func(fn func()) (ret *results.Result) {
		defer func() {
			thing := recover()
			if thing == nil {
				ret = results.NewResult(cmpName, expectType).Because("function did not panic")
			} else if err, ok := thing.(error); ok {
				if ret = ErrLike(stringOrError)(err); ret != nil {
					ret.ResetName(cmpName, expectType).Actual(err)
				}
			} else if str, ok := thing.(string); ok {
				if target, ok := stringOrError.(string); ok {
					if !strings.Contains(str, target) {
						ret = results.NewResult(cmpName, expectType).
							Because("Actual is missing substring.").
							Actual(str).
							Expected(target)
					}
				} else {
					ret = results.NewResult(cmpName, expectType).
						Because("Actual panic value was a string, not %s.", expectType).
						Actual(str).
						Expected(target)
				}

			} else {
				ret = results.NewResult(cmpName, expectType).
					Because("Recovered data was not nil, `error` or `string`").
					Actualf("%#v (type %T)", thing, thing)
			}
		}()

		fn()
		return
	}
}
