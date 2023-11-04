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
	"testing"

	"go.chromium.org/luci/common/testing/typed"
)

// TestShouldContainKey checks if ShouldContain correctly identifies whether a key is in a map.
func TestShouldContainKey(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		haystack map[string]int
		needle   string
		ok       bool
	}{
		{
			name:     "nil map",
			haystack: nil,
			needle:   "a",
			ok:       false,
		},
	}

	for _, tt := range cases {
		tt := tt
		res := ShouldContainKey(tt.haystack)(tt.needle)
		ok := res == nil
		if diff := typed.Diff(ok, tt.ok); diff != "" {
			t.Errorf("unexpected diff (-want +got): %s", diff)
		}
	}
}
