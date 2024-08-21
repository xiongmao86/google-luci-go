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

package recipespy

import (
	"context"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"google.golang.org/protobuf/encoding/protojson"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/system/filesystem"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/comparison"
	"go.chromium.org/luci/common/testing/truth/option"
	"go.chromium.org/luci/common/testing/truth/should"
	recipepb "go.chromium.org/luci/recipes_py/proto"
)

func TestBundle(t *testing.T) {
	t.Parallel()

	repoDir := filepath.Join("testdata", "example_repo")
	_ = os.Remove(filepath.Join(repoDir, "recipes", ".gitignore"))
	assert.That(t, filesystem.Copy(
		filepath.Join(repoDir, "recipes", ".gitignore"),
		filepath.Join(repoDir, "recipes", ".gitignore.tmpl"),
		0640), should.ErrLike(nil))
	t.Cleanup(func() {
		_ = os.Remove(filepath.Join(repoDir, "recipes", ".gitignore"))
	})
	t.Run("comprehensive", func(t *testing.T) {
		dest := t.TempDir()
		assert.That(t, Bundle(context.Background(), repoDir, dest, nil), should.ErrLike(nil))
		assertEqualTree(t, filepath.Join("testdata", "expected_bundle"), dest)
	})

	t.Run("local override", func(t *testing.T) {
		overrideRepo, dest := t.TempDir(), t.TempDir()
		overrideCfgPath := filepath.Join(overrideRepo, filepath.Join(cfgPathSegments...))
		assert.That(t, os.MkdirAll(filepath.Dir(overrideCfgPath), 0755), should.ErrLike(nil))
		cfg, err := protojson.Marshal(&recipepb.RepoSpec{
			ApiVersion: 2,
			RepoName:   "dep_repo",
		})
		assert.That(t, err, should.ErrLike(nil))
		assert.That(t, os.WriteFile(overrideCfgPath, []byte(cfg), 0644), should.ErrLike(nil))

		assert.That(t, os.MkdirAll(filepath.Join(overrideRepo, "recipes"), 0755), should.ErrLike(nil))
		assert.That(t, os.WriteFile(filepath.Join(overrideRepo, "recipes", "hi.py"), []byte("print('hi')"), 0644), should.ErrLike(nil))
		assert.That(t, Bundle(context.Background(), repoDir, dest, map[string]string{
			"dep_repo": overrideRepo,
		}), should.ErrLike(nil))
		assertEqualTree(t, overrideRepo, filepath.Join(dest, "dep_repo"))
	})

	t.Run("repo path not provided", func(t *testing.T) {
		assert.That(t, Bundle(context.Background(), "", "whatever", nil), should.ErrLike("repoPath is required"))
	})
	t.Run("dest not provided", func(t *testing.T) {
		assert.That(t, Bundle(context.Background(), repoDir, "", nil), should.ErrLike("destination is required"))
	})
	t.Run("empty dest", func(t *testing.T) {
		dest := t.TempDir()
		f, err := os.Create(filepath.Join(dest, "foo"))
		assert.That(t, err, should.ErrLike(nil))
		defer func() { _ = f.Close() }()
		assert.That(t, Bundle(context.Background(), repoDir, dest, nil), should.ErrLike("exists but the directory is not empty"))
	})
	t.Run("unused override", func(t *testing.T) {
		assert.That(t, Bundle(context.Background(), repoDir, t.TempDir(), map[string]string{
			"unknown_dep": t.TempDir(),
		}), should.ErrLike("overrides unknown_dep provided but not used"))
	})
}

func assertEqualTree(t *testing.T, expected, actual string) {
	t.Helper()
	allActualPaths := make(stringset.Set) // relative to actual
	actualFS := os.DirFS(actual)
	err := fs.WalkDir(actualFS, ".", func(p string, d fs.DirEntry, err error) error {
		assert.That(t, err, should.ErrLike(nil))
		allActualPaths.Add(p)
		return nil
	})
	assert.That(t, err, should.ErrLike(nil), option.LineContext())

	expectedFS := os.DirFS(expected)
	err = fs.WalkDir(expectedFS, ".", func(p string, d fs.DirEntry, err error) error {
		assert.That(t, err, should.ErrLike(nil))
		assert.Loosely(t, allActualPaths, should.ContainKey(p))
		allActualPaths.Del(p)

		switch actualFile := filepath.Join(actual, filepath.FromSlash(p)); {
		case d.IsDir():
			info, err := os.Stat(actualFile)
			assert.That(t, err, should.ErrLike(nil))
			assert.That(t, info.IsDir(), should.BeTrue)
		default:
			assert.That(t, d.Type().IsRegular(), should.BeTrue)
			expectedFile, err := expectedFS.Open(p)
			assert.That(t, err, should.ErrLike(nil))
			defer func() { _ = expectedFile.Close() }()
			// expectedInfo, err := expectedFile.Stat()
			// assert.That(t, err, should.ErrLike(nil))
			actualFile, err := actualFS.Open(p)
			assert.That(t, err, should.ErrLike(nil))
			defer func() { _ = actualFile.Close() }()
			actualInfo, err := actualFile.Stat()
			assert.That(t, err, should.ErrLike(nil))
			assert.That(t, actualInfo.Mode().IsRegular(), should.BeTrue)
			// assert.That(t, actualInfo.Mode().Perm(), should.Equal(expectedInfo.Mode().Perm()))

			expectedContent, err := io.ReadAll(expectedFile)
			assert.That(t, err, should.ErrLike(nil))
			actualContent, err := io.ReadAll(actualFile)
			assert.That(t, err, should.ErrLike(nil), option.LineContext())
			assert.That(t, string(actualContent), should.Equal(string(expectedContent)))
		}
		return nil
	})
	assert.That(t, err, should.ErrLike(nil), option.LineContext())
	assert.Loosely(t, allActualPaths,
		comparison.Func[any](should.BeEmpty), option.LineContext())
}

func BenchmarkBundlingBuildRepo(b *testing.B) {
	tmpDir := b.TempDir()
	checkout := filepath.Join(tmpDir, "checkout")
	_, err := git.PlainClone(checkout, false, &git.CloneOptions{
		URL:           "https://chromium.googlesource.com/chromium/tools/build",
		ReferenceName: plumbing.ReferenceName("refs/heads/main"),
		SingleBranch:  true,
		Depth:         1,
	})
	assert.That(b, err, should.ErrLike(nil))

	// this will download all the dependencies.
	cmd := exec.Command(filepath.Join("recipes", "recipes.py"), "fetch")
	cmd.Dir = checkout
	assert.That(b, cmd.Run(), should.ErrLike(nil))
	b.ResetTimer()
	for range b.N {
		bundleDir, err := os.MkdirTemp(tmpDir, "bundle_*")
		assert.That(b, err, should.ErrLike(nil))
		err = Bundle(context.Background(), checkout, bundleDir, nil)
		assert.That(b, err, should.ErrLike(nil))
	}
}
