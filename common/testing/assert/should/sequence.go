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

	"go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/result"
)

// BeIn returns a Comparison which checks to see if `actual` is equal to any of
// the entries in `items`.
//
// Comparison is done via simple equality check.
func BeIn[T comparable](items ...T) assert.Comparison[T] {
	return func(actual T) *result.Failure {
		for _, item := range items {
			if actual == item {
				return nil
			}
		}
		return &result.Failure{
			Comparison:      "should.BeIn",
			ComparisonTypes: reflect.TypeOf(actual).Name(),
			Expected:        items,
		}
	}
}

// NotBeIn returns a Comparison which checks to see if `actual` is not equal to
// any of the entries in `items`.
//
// Comparison is done via simple equality check.
func NotBeIn[T comparable](items ...T) assert.Comparison[T] {
	return func(actual T) *result.Failure {
		for _, item := range items {
			if actual == item {
				return &result.Failure{
					Comparison:      "should.NotBeIn",
					ComparisonTypes: reflect.TypeOf(actual).Name(),
				}
			}
		}
		return nil
	}
}

// Contain returns a Comparison which checks to see if `actual` contains `item`.
//
// Comparison is done via simple equality check.
func Contain[T comparable](target T) assert.Comparison[[]T] {
	return func(actual []T) *result.Failure {
		for _, item := range actual {
			if item == target {
				return nil
			}
		}
		return &result.Failure{
			Comparison:      "should.Contain",
			ComparisonTypes: reflect.TypeOf(actual).Name(),
			Expected:        target,
		}
	}
}

// NotContain returns a Comparison which checks to see if `actual` does not contain `item`.
//
// Comparison is done via simple equality check.
func NotContain[T comparable](target T) assert.Comparison[[]T] {
	return func(actual []T) *result.Failure {
		for _, item := range actual {
			if item == target {
				return &result.Failure{
					Comparison:      "should.NotContain",
					ComparisonTypes: reflect.TypeOf(actual).Name(),
					Expected:        target,
				}
			}
		}
		return nil
	}
}
