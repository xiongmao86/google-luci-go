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

package fileutil

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/comparison"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestCopyTree(t *testing.T) {
	t.Parallel()

	t.Run("simple", func(t *testing.T) {
		srcTree := t.TempDir()
		createTempFile(t, srcTree, "some content", 0o744)
		destTree := filepath.Join(t.TempDir(), "dest")
		assert.That(t, CopyTree(srcTree, destTree, nil), should.ErrLike(nil))
		assertSameTree(t, srcTree, destTree)
	})
	t.Run("nested", func(t *testing.T) {
		// srcTree
		//   | - file
		//   | - a
		//   |   | - file
		//   |
		//   | - b
		//       | - c
		//           | - file
		//           | - file
		srcTree := t.TempDir()
		createTempFile(t, srcTree, "cool stuff", 0o700)
		createTempFile(t, filepath.Join(srcTree, "a"), "awesome", 0o600)
		createTempFile(t, filepath.Join(srcTree, "b", "c"), "hello", 0o644)
		createTempFile(t, filepath.Join(srcTree, "b", "c"), "world", 0o666)

		destTree := filepath.Join(t.TempDir(), "dest")
		assert.That(t, CopyTree(srcTree, destTree, nil), should.ErrLike(nil))
		assertSameTree(t, srcTree, destTree)
	})

	t.Run("symlink", func(t *testing.T) {
		t.Run("follow symlink", func(t *testing.T) {
			temp := t.TempDir()
			file := createTempFile(t, temp, "some content", 0o744)

			srcTree, err := os.MkdirTemp(temp, "src")
			assert.That(t, err, should.ErrLike(nil))
			symlink := filepath.Join(srcTree, "link")
			assert.That(t, os.Symlink(file.Name(), symlink), should.ErrLike(nil))

			destTree := filepath.Join(t.TempDir(), "dest")
			assert.That(t, CopyTree(srcTree, destTree, &CopyTreeOpts{
				FollowSymlinks: true,
			}), should.ErrLike(nil))
			destInfo, err := os.Lstat(filepath.Join(destTree, "link"))
			assert.That(t, err, should.ErrLike(nil))
			assert.That(t, isSymlink(destInfo.Mode()), should.BeFalse)
			content, err := os.ReadFile(filepath.Join(destTree, "link"))
			assert.That(t, err, should.ErrLike(nil))
			assert.That(t, string(content), should.Equal("some content"))
			assert.That(t, destInfo.Mode().Perm(), should.Equal(fs.FileMode(0o744)))
		})

		t.Run("not follow symlink", func(t *testing.T) {
			temp := t.TempDir()
			file := createTempFile(t, temp, "some content", 0o744)

			srcTree, err := os.MkdirTemp(temp, "src")
			assert.That(t, err, should.ErrLike(nil))
			symlink := filepath.Join(srcTree, "link")
			assert.That(t, os.Symlink(file.Name(), symlink), should.ErrLike(nil))

			destTree := filepath.Join(t.TempDir(), "dest")
			assert.That(t, CopyTree(srcTree, destTree, &CopyTreeOpts{
				FollowSymlinks: false,
			}), should.ErrLike(nil))
			destInfo, err := os.Lstat(filepath.Join(destTree, "link"))
			assert.That(t, err, should.ErrLike(nil))
			assert.That(t, isSymlink(destInfo.Mode()), should.BeTrue)
			resolved, err := os.Readlink(filepath.Join(destTree, "link"))
			assert.That(t, err, should.ErrLike(nil))
			assert.That(t, resolved, should.Equal(file.Name()))
		})
	})

	t.Run("ignore", func(t *testing.T) {
		temp := t.TempDir()
		srcTree := filepath.Join(temp, "src")
		ignored := createTempFile(t, filepath.Join(srcTree, "dir"), "content for ignored file", 0o600)

		t.Run("ignore file", func(t *testing.T) {
			destTree := filepath.Join(temp, "dest-ignore-file")
			assert.That(t, CopyTree(srcTree, destTree, &CopyTreeOpts{
				Ignore: func(path string, d fs.DirEntry) bool {
					return filepath.Base(path) == filepath.Base(ignored.Name())
				},
			}), should.ErrLike(nil))

			_, err := os.Stat(filepath.Join(destTree, "dir"))
			assert.That(t, err, should.ErrLike(nil))
			_, err = os.Stat(filepath.Join(destTree, "dir", ignored.Name()))
			assert.That(t, err, should.ErrLike(fs.ErrNotExist))
		})

		t.Run("ignore dir", func(t *testing.T) {
			destTree := filepath.Join(temp, "dest-ignore-dir")
			assert.That(t, CopyTree(srcTree, destTree, &CopyTreeOpts{
				Ignore: func(path string, d fs.DirEntry) bool {
					return d.IsDir()
				},
			}), should.ErrLike(nil))

			_, err := os.Stat(filepath.Join(destTree, "dir"))
			assert.That(t, err, should.ErrLike(fs.ErrNotExist))
		})
	})
}

func createTempFile(t *testing.T, dir string, content string, perm fs.FileMode) *os.File {
	t.Helper()
	assert.That(t, os.MkdirAll(dir, fs.ModePerm), should.ErrLike(nil))
	file, err := os.CreateTemp(dir, "")
	assert.That(t, err, should.ErrLike(nil).WithLineContext())
	_, err = file.WriteString(content)
	assert.That(t, err, should.ErrLike(nil).WithLineContext())
	assert.That(t, file.Chmod(perm), should.ErrLike(nil).WithLineContext())
	return file
}

func assertSameTree(t *testing.T, src, dest string) {
	t.Helper()

	destPaths := make(stringset.Set) // relative to dest
	err := filepath.WalkDir(dest, func(path string, d fs.DirEntry, err error) error {
		assert.That(t, err, should.ErrLike(nil).WithLineContext())
		relPath, err := filepath.Rel(dest, path)
		assert.That(t, err, should.ErrLike(nil).WithLineContext())
		destPaths.Add(relPath)
		return nil
	})
	assert.That(t, err, should.ErrLike(nil).WithLineContext())

	err = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		t.Helper()
		assert.That(t, err, should.ErrLike(nil).WithLineContext())
		relPath, err := filepath.Rel(src, path)
		assert.That(t, err, should.ErrLike(nil).WithLineContext())
		assert.Loosely(t, destPaths, should.ContainKey(relPath).WithLineContext())
		destPaths.Del(relPath)

		switch dest := filepath.Join(dest, relPath); {
		case d.IsDir():
			info, err := os.Lstat(dest)
			assert.That(t, err, should.ErrLike(nil).WithLineContext())
			assert.That(t, info.IsDir(), comparison.Func[bool](should.BeTrue).WithLineContext())
		default:
			assert.That(t, d.Type().IsRegular(), comparison.Func[bool](should.BeTrue).
				WithLineContext())
			srcInfo, err := os.Stat(path)
			assert.That(t, err, should.ErrLike(nil).WithLineContext())
			destInfo, err := os.Stat(dest)
			assert.That(t, err, should.ErrLike(nil).WithLineContext())
			assert.That(t, destInfo.Mode().IsRegular(),
				comparison.Func[bool](should.BeTrue).WithLineContext())
			assert.That(t, destInfo.Mode().Perm(),
				should.Equal(srcInfo.Mode().Perm()).WithLineContext())

			srcContent, err := os.ReadFile(path)
			assert.That(t, err, should.ErrLike(nil).WithLineContext())
			destContent, err := os.ReadFile(dest)
			assert.That(t, err, should.ErrLike(nil).WithLineContext())
			assert.That(t, string(destContent), should.Equal(string(srcContent)))
		}
		return nil
	})
	assert.That(t, err, should.ErrLike(nil).WithLineContext())
	assert.Loosely(t, destPaths,
		comparison.Func[any](should.BeEmpty).WithLineContext())
}
