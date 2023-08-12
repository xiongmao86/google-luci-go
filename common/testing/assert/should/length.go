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

	"go.chromium.org/luci/common/testing/assert/result"
)

func getLen(cmpName string, anything any) int {
	defer func() {
		if recover() != nil {
			panic(fmt.Errorf("%s: %T does not support `len()`", cmpName, anything))
		}
	}()
	rval := reflect.ValueOf(anything)
	return rval.Len()
}

// HaveLength returns a Comparison which expects `actual` to have the given
// length.
//
// Supports all values which work with the `len()` builtin function.
//
// TODO: Improve this when there is a `Lengthable` type constraint.
func HaveLength(target int) result.Comparison[any] {
	cmpName := "should.HaveLength"
	return func(actual any) *result.Result {
		l := getLen(cmpName, actual)
		if l == target {
			return nil
		}

		return result.New(cmpName, reflect.TypeOf(actual)).
			Diff(l, target).
			DiffHintNames("len(actual)", "expected")
	}
}

// BeEmpty is a Comparison which expects `actual` to have length 0.
//
// Supports all values which work with the `len()` builtin function.
//
// TODO: Improve this when there is a `Lengthable` type constraint.
func BeEmpty(actual any) *result.Result {
	cmpName := "should.BeEmpty"
	l := getLen(cmpName, actual)
	if l == 0 {
		return nil
	}

	return result.New(cmpName, reflect.TypeOf(actual)).Diff(l, 0)
}

// NotBeEmpty is a Comparison which expects `actual` to have a non-0
// length.
//
// Supports all values which work with the `len()` builtin function.
//
// TODO: Improve this when there is a `Lengthable` type constraint.
func NotBeEmpty(actual any) *result.Result {
	cmpName := "should.NotBeEmpty"
	if getLen(cmpName, actual) != 0 {
		return nil
	}
	return result.New(cmpName, reflect.TypeOf(actual))
}
