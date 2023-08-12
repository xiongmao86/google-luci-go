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

package result

import (
	"testing"
)

// TestToUntypedSmokeTest checks that ToUntyped returns a valid comparison.
func TestToUntypedSmokeTest(t *testing.T) {
	t.Parallel()

	if res := Comparison[int](comparison).ToUntyped()(4); res != nil {
		t.Errorf("unexpected diff: %s", res.Render())
	}
}

// equal is a simple comparison that just checks if two ints are equal.
func equal(a int, b int) *Result {
	if a == b {
		return nil
	}
	return &Result{ok: true}
}

// comparison is equal(4, ...).
func comparison(b int) *Result {
	return equal(4, b)
}
