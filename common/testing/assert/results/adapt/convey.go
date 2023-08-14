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

// Package adapt provides a temporary symbol which converts a convey-style
// comparison of the type:
//
//	func(actual any, expected ...any)
//
// Into an assert compatible symbol:
//
//	comparisons.Comparison[any]
package adapt

import (
	"fmt"
	"reflect"
	"runtime"

	"go.chromium.org/luci/common/testing/assert/comparisons"
	"go.chromium.org/luci/common/testing/assert/results"
)

// Convey takes an old convey-style comparison and converts it to an
// comparisons.Comparison.
//
// This is intended to be a temporary tool which should only be used during the
// transitional period where we switch away from Convey style assertions. Code
// using this adapter should be rewritten to exclusively use results.
//
// # Example
//
//	Assert(t, actualValue, adapt.Convey(myCustomConveyFunction)(expected))
func Convey(oldComparison func(actual any, expected ...any) string) func(expected ...any) comparisons.Comparison[any] {
	return func(expected ...any) comparisons.Comparison[any] {
		return func(actual any) *results.Result {
			text := oldComparison(actual, expected...)
			if text == "" {
				return nil
			}
			name := runtime.FuncForPC(reflect.ValueOf(oldComparison).Pointer()).Name()
			return results.NewResult(fmt.Sprintf("adapt.Convey(%s)", name)).Because(text)
		}
	}
}
