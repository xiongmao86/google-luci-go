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
	"reflect"

	"go.chromium.org/luci/common/testing/assert/comparisons"
	"go.chromium.org/luci/common/testing/assert/results"
)

func canLen(anything reflect.Value) bool {
	switch anything.Kind() {
	case reflect.Array, reflect.Slice, reflect.Map, reflect.String, reflect.Chan:
		return true
	case reflect.Pointer:
		return anything.Type().Elem().Kind() == reflect.Array
	}
	return false
}

func getLen(cmpName string, anything any) (int, *results.Result) {
	val := reflect.ValueOf(anything)
	if !canLen(val) {
		return 0, results.NewResult(cmpName).
			Because("%T does not support `len()`", anything)
	}
	rval := reflect.ValueOf(anything)
	return rval.Len(), nil
}

// HaveLength returns a Comparison which expects `actual` to have the given
// length.
//
// Supports all values which work with the `len()` builtin function.
//
// TODO: Improve this when there is a `Lengthable` type constraint.
func HaveLength(expected int) comparisons.Comparison[any] {
	const cmpName = "should.HaveLength"

	return func(actual any) *results.Result {
		l, rslt := getLen(cmpName, actual)
		if rslt != nil {
			return rslt
		}
		if l == expected {
			return nil
		}

		return results.NewResult(cmpName, reflect.TypeOf(actual)).
			SetDiff(l, expected).
			SetDiffHintNames("len(actual)", "expected", "")
	}
}

// BeEmpty is a Comparison which expects `actual` to have length 0.
//
// Supports all values which work with the `len()` builtin function.
//
// TODO: Improve this when there is a `Lengthable` type constraint.
func BeEmpty(actual any) *results.Result {
	const cmpName = "should.BeEmpty"

	l, rslt := getLen(cmpName, actual)
	if rslt != nil {
		return rslt
	}
	if l == 0 {
		return nil
	}

	return results.NewResult(cmpName, reflect.TypeOf(actual))
}

// NotBeEmpty is a Comparison which expects `actual` to have a non-0
// length.
//
// Supports all values which work with the `len()` builtin function.
//
// TODO: Improve this when there is a `Lengthable` type constraint.
func NotBeEmpty(actual any) *results.Result {
	const cmpName = "should.NotBeEmpty"

	l, rslt := getLen(cmpName, actual)
	if rslt != nil {
		return rslt
	}
	if l != 0 {
		return nil
	}
	return results.NewResult(cmpName, reflect.TypeOf(actual))
}
