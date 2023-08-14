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

	"go.chromium.org/luci/common/data"
	"go.chromium.org/luci/common/testing/assert/comparisons"
	"go.chromium.org/luci/common/testing/assert/results"
)

func mapContainsImpl[K comparable](cmpName string, aMap any, key K) (has bool, rslt *results.Result) {
	aMapT := reflect.TypeOf(aMap)
	if aMapT.Kind() != reflect.Map {
		return false, results.NewResult(cmpName).Because("Actual is not a map (got %T)", aMap)
	}
	keyT := aMapT.Key()

	toLookup := reflect.New(keyT).Elem()
	if !data.LosslessConvertToReflect(key, toLookup) {
		return false, results.NewResult(cmpName).Because("map's key type (%s) is not convertable to %T", keyT, key)
	}
	val := reflect.ValueOf(aMap).MapIndex(toLookup)
	return val.IsValid(), nil
}

func ContainKey[K comparable](key K) comparisons.Comparison[any] {
	const cmpName = "should.ContainKey"

	// NOTE: Go doesn't have something like a `rest` type where we could express
	// that this is an comparisons.Comparison[map[K]????]... so we have to accept `any`
	// here.
	return func(actual any) *results.Result {
		has, rslt := mapContainsImpl(cmpName, actual, key)
		if has || rslt != nil {
			return rslt
		}
		return results.NewResult(cmpName).Expected(key)
	}
}

func NotContainKey[K comparable](key K) comparisons.Comparison[any] {
	const cmpName = "should.NotContainKey"

	// NOTE: Go doesn't have something like a `rest` type where we could express
	// that this is an comparisons.Comparison[map[K]????]... so we have to accept `any`
	// here.
	return func(actual any) *results.Result {
		has, rslt := mapContainsImpl(cmpName, actual, key)
		if !has || rslt != nil {
			return rslt
		}
		return results.NewResult(cmpName).AddValue("Bad key", key)
	}
}
