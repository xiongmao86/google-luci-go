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

	"go.chromium.org/luci/common/testing/assert/result"
)

func isNil(cmpName string, actual any) (isNil bool, ret *result.Result) {
	defer func() {
		if recover() != nil {
			ret = result.New(cmpName).Because("`%T` cannot be checked for nil", actual)
		}
	}()
	isNil = reflect.ValueOf(actual).IsNil()
	return
}

// BeNil implements result.Comparison[any] and asserts that `actual` is:
//
//   - an untyped `nil` (i.e. `any(nil)`); OR
//   - a typed nil (e.g. `any((*concreteType)(nil))`)
//
// Note that this is a slightly stricter form than should.BeZero.
func BeNil(actual any) *result.Result {
	cmpName := "should.BeNil"

	if actual == nil {
		return nil
	}
	if isNil, rslt := isNil(cmpName, actual); isNil || rslt != nil {
		return rslt
	}

	return result.New(cmpName).Actual(actual)
}

// NotBeNil implements result.Comparison[any] and asserts that `actual` is
// a non-nil nillable value.
//
// Note that this is a slightly stricter form than should.NotBeZero.
func NotBeNil(actual any) *result.Result {
	cmpName := "should.NotBeNil"

	if actual != nil {
		if isNil, rslt := isNil(cmpName, actual); !isNil || rslt != nil {
			return rslt
		}
	}

	return result.New(cmpName)
}

// BeZero implements result.Comparison[any] and asserts that `actual` is a zero
// value.
//
//   - an untyped `nil` (i.e. `any(nil)`); OR
//   - a typed zero (i.e. the default value of any type).
func BeZero(actual any) *result.Result {
	cmpName := "should.BeZero"

	if actual == nil {
		return nil
	}
	if reflect.ValueOf(actual).IsZero() {
		return nil
	}

	return result.New(cmpName, reflect.TypeOf(actual)).
		Actual(actual).
		Because("Actual is not zero-valued.")
}

// NotBeZero implements result.Comparison[any] and asserts that `actual` is
// a non-zero value.
func NotBeZero(actual any) *result.Result {
	cmpName := "should.NotBeZero"

	if actual != nil {
		if !reflect.ValueOf(actual).IsZero() {
			return nil
		}
	}

	return result.New(cmpName, reflect.TypeOf(actual)).
		Because("Actual is not zero-valued.")
}
