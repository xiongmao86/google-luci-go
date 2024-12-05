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

package constellation

import (
	"context"
	"path/filepath"
	"testing"

	"go.chromium.org/luci/common/exec/execmock"
	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestGeneralFetcher(t *testing.T) {
	ctx := execmock.Init(context.Background())

	ftt.Run("gitmodule - clean", t, func(t *ftt.Test) {
		c := &Constellation{
			Repo:   "googlesource://host/path/to/repo/+/path/to/lucicfg/constellation",
			Module: "//dir/submodule",
		}
		execmock.Simple.WithArgs("git", "-C", filepath.FromSlash("/path/to/repo/entry"), "rev-parse").Mock(
			ctx, execmock.SimpleInput{Stdout: "/path/to/repo\n"},
		)
		execmock.Simple.WithArgs("git", "-C", filepath.FromSlash("/path/to/repo/dir/submodule"), "rev-parse").Mock(
			ctx, execmock.SimpleInput{Stdout: filepath.FromSlash("/path/to/repo/dir/submodule\n")},
		)
		execmock.Simple.WithArgs("git", "-C", "/path/to/repo", "ls-tree").Mock(
			ctx, execmock.SimpleInput{Stdout: "160000 commit c998a6bfd1f0a7f24290153581340a23a1a51dfe\tdir/submodule\n"},
		)
		execmock.Simple.WithArgs("git", "-C", filepath.FromSlash("/path/to/repo/dir/submodule"), "status").Mock(
			ctx, execmock.SimpleInput{Stdout: "\n"},
		)
		err := GeneralFetcher(ctx, filepath.FromSlash("/path/to/repo/entry/"), c)
		assert.ErrIsLike(t, err, nil)
		assert.Loosely(t, c, should.Match(&Constellation{
			Repo:   "googlesource://host/path/to/repo/+/path/to/lucicfg/constellation",
			Module: "//dir/submodule",
			Commit: "c998a6bfd1f0a7f24290153581340a23a1a51dfe",

			RequirementsFile: "/path/to/repo/dir/submodule/path/to/lucicfg/constellation/" + LucicfgRequirements,
		}))
	})
}
