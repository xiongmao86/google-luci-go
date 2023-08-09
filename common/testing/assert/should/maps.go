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

	"go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/result"
)

func mapContainsImpl[K comparable](cmpName string, actual any, key K) (has bool, rslt *result.Failure) {
	actualT := reflect.TypeOf(actual)
	if actualT.Kind() != reflect.Map {
		return false, &result.Failure{
			Comparison: cmpName,
			Because:    fmt.Sprintf("Actual is not a map (got %T)", actual),
		}
	}
	keyT := actualT.Key()
	if !keyT.ConvertibleTo(reflect.TypeOf(key)) {
		return false, &result.Failure{
			Comparison: cmpName,
			Because:    fmt.Sprintf("Actual map's key type (%s) is not convertable to %T", keyT, key),
		}
	}
	val := reflect.ValueOf(actual).MapIndex(reflect.ValueOf(key).Convert(keyT))
	return val.IsValid(), nil
}

func ContainKey[K comparable](key K) assert.Comparison[any] {
	cmpName := "should.ContainKey"

	// NOTE: Go doesn't have something like a `rest` type where we could express
	// that this is an assert.Comparison[map[K]????]... so we have to accept `any`
	// here.
	return func(actual any) *result.Failure {
		has, rslt := mapContainsImpl(cmpName, actual, key)
		if has || rslt != nil {
			return rslt
		}
		if has {
			return nil
		}
		return &result.Failure{
			Comparison: cmpName,
			Expected:   key,
		}
	}
}

func NotContainKey[K comparable](key K) assert.Comparison[any] {
	cmpName := "should.NotContainKey"

	// NOTE: Go doesn't have something like a `rest` type where we could express
	// that this is an assert.Comparison[map[K]????]... so we have to accept `any`
	// here.
	return func(actual any) *result.Failure {
		has, rslt := mapContainsImpl(cmpName, actual, key)
		if has || rslt != nil {
			return rslt
		}
		if !has {
			return nil
		}
		return &result.Failure{
			Comparison: cmpName,
			Expected:   key,
		}
	}
}
