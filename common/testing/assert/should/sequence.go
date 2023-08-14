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

// BeIn returns a Comparison which checks to see if `actual` is equal to any of
// the entries in `items`.
//
// Comparison is done via simple equality check.
func BeIn[T comparable](collection ...T) comparisons.Comparison[T] {
	return func(actual T) *results.Result {
		for _, obj := range collection {
			if actual == obj {
				return nil
			}
		}
		return results.NewResult("should.BeIn", reflect.TypeOf(actual)).
			AddValue("Item", actual).AddValue("Collection", collection)
	}
}

// NotBeIn returns a Comparison which checks to see if `actual` is not equal to
// any of the entries in `collection`.
//
// Comparison is done via simple equality check.
func NotBeIn[T comparable](collection ...T) comparisons.Comparison[T] {
	return func(actual T) *results.Result {
		for _, item := range collection {
			if actual == item {
				return results.NewResult("should.NotBeIn", reflect.TypeOf(actual)).
					AddValue("Item", actual).AddValue("Collection", collection)
			}
		}
		return nil
	}
}

// Contain returns a Comparison which checks to see if `actual` contains `item`.
//
// Comparison is done via simple equality check.
func Contain[T comparable](target T) comparisons.Comparison[[]T] {
	return func(actual []T) *results.Result {
		for _, item := range actual {
			if item == target {
				return nil
			}
		}
		return results.NewResult("should.Contain", reflect.TypeOf(actual)).
			AddValue("Collection", actual).AddValue("Item", target)
	}
}

// NotContain returns a Comparison which checks to see if `actual` does not contain `item`.
//
// Comparison is done via simple equality check.
func NotContain[T comparable](target T) comparisons.Comparison[[]T] {
	return func(actual []T) *results.Result {
		for _, item := range actual {
			if item == target {
				return results.NewResult("should.NotContain", reflect.TypeOf(actual)).
					AddValue("Collection", actual).AddValue("Item", target)
			}
		}
		return nil
	}
}
