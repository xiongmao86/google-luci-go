// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package should

import (
	"github.com/google/go-cmp/cmp"

	"go.chromium.org/luci/common/testing/assert/comparisons"
	"go.chromium.org/luci/common/testing/assert/results"
)

// ShouldContainKey checks if the map contains the the expected key or not.
func ShouldContainKey[K comparable, V any](haystack map[K]V, opts ...cmp.Option) comparisons.Comparison[K] {
	const cmpName = "should.ContainKey"

	return func(needle K) *results.Result {
		if len(haystack) == 0 {
			if haystack == nil {
				return results.NewResult(cmpName).Because("the map is nil")
			}
			return results.NewResult(cmpName).Because("the map is empty but not nil (but still empty)")
		}
		_, ok := haystack[needle]
		if !ok {
			return results.NewResult(cmpName).Because("the map does not contain the item")
		}
		return nil
	}
}
