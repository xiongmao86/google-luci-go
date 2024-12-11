// Copyright 2024 The LUCI Authors.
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

package directoryocclusion

import (
	"testing"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestDirectoryOcclusion(t *testing.T) {
	t.Parallel()

	ftt.Run("DirectoryOcclusion", t, func(t *ftt.Test) {
		cases := []struct {
			name string
			dirs map[string][]string // odd elements are owners, even elements are notes
			merr errors.MultiError
		}{
			// good
			{
				name: "empty",
				dirs: map[string][]string{},
				merr: nil,
			},
			{
				name: "no_conflict_pathes_don't_overlap",
				dirs: map[string][]string{
					"a/b": {"owner1", "note"},
					"c/d": {"owner2", "note"},
					"c/e": {"owner3", "note"},
				},
				merr: nil,
			},
			{
				name: "no_conflict_pathes_all_same_user",
				dirs: map[string][]string{
					"a/b":     {"owner1", "note1", "owner1", "note2"},
					"a/b/c/d": {"owner1", "note1"},
				},
				merr: nil,
			},
			// conflicting
			// {
			// 	name: "conflict_pathes_overlap",
			// 	dirs: map[string][]string{
			// 		"a/b":     {"owner1", "note"},
			// 		"a/b/c/d": {"owner2", "note"},
			// 	},
			// 	merr: errors.MultiError{
			// 		"",
			// 	},
			// },
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *ftt.Test) {
				chk := NewChecker("")
				for dir, on := range tc.dirs {
					assert.That(t, len(on)%2, should.Equal(0))
					for i := 0; i < len(on); i += 2 {
						chk.Add(dir, on[i], on[i+1])
					}
				}
				merr := chk.Conflicts()
				assert.Loosely(t, merr, should.Match(tc.merr))
			})
		}
	})
}
