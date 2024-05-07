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
	"fmt"
	"reflect"
	"strings"

	"go.chromium.org/luci/common/testing/assert/comparison"
)

// Panic checks whether a function panics.
func Panic(fn func()) (ret *comparison.Failure) {
	defer func() {
		if thing := recover(); thing == nil {
			ret = comparison.NewFailureBuilder("should.Panic").Failure
		}
	}()

	fn()
	return
}

// PanicLike checks whether a function panics like a string or an error, which is cool.
func PanicLike(stringOrError any) comparison.Func[func()] {
	const cmpName = "should.PanicLike"

	var expectType reflect.Type
	switch stringOrError.(type) {
	case string:
		expectType = reflect.TypeOf("")
	case error:
		expectType = reflect.TypeOf((*error)(nil)).Elem()
	default:
		panic(fmt.Errorf("PanicLike expects a string or an error, got %T", stringOrError))
	}

	return func(fn func()) (ret *comparison.Failure) {
		defer func() {
			thing := recover()
			if thing == nil {
				ret = comparison.NewFailureBuilder(cmpName, expectType).Because("function did not panic").Failure
			} else if err, ok := thing.(error); ok {
				if ret = ErrLike(stringOrError)(err); ret != nil {
					comparison.SetFailureComparison(ret, cmpName, expectType)
				}
			} else if str, ok := thing.(string); ok {
				if target, ok := stringOrError.(string); ok {
					if !strings.Contains(str, target) {
						ret = comparison.NewFailureBuilder(cmpName, expectType).
							Because("Actual is missing substring.").
							Actual(str).
							Expected(target).
							Failure
					}
				} else {
					ret = comparison.NewFailureBuilder(cmpName, expectType).
						Because("Actual panic value was a string, not %s.", expectType).
						Actual(str).
						Expected(target).
						Failure
				}

			} else {
				ret = comparison.NewFailureBuilder(cmpName, expectType).
					Because("Recovered data was not nil, `error` or `string`").
					AddFormattedFinding("diff", "%#v (type %T)", thing, thing).
					Failure
			}
		}()

		fn()
		return
	}
}
