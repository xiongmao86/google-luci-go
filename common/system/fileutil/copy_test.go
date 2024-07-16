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

	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestCopyFile(t *testing.T) {
	t.Parallel()
	srcDir, destDir := t.TempDir(), t.TempDir()
	const fileContent = "some file content\n"

	srcFile, err := os.CreateTemp(srcDir, "src-*")
	assert.That(t, err, should.ErrLike(nil))
	_, err = srcFile.WriteString(fileContent)
	assert.That(t, err, should.ErrLike(nil))
	t.Run("regular file", func(t *testing.T) {
		t.Run("nonexistent dest file", func(t *testing.T) {
			destFile, err := os.CreateTemp(destDir, "dest-*")
			assert.That(t, err, should.ErrLike(nil))
			dest := destFile.Name()
			assert.That(t, os.Remove(dest), should.ErrLike(nil))
			assert.That(t, CopyFile(srcFile.Name(), dest, false), should.ErrLike(nil))
			content, err := os.ReadFile(dest)
			assert.That(t, err, should.ErrLike(nil))
			assert.That(t, string(content), should.Equal(fileContent))
		})

		t.Run("overwrite existing file", func(t *testing.T) {
			destFile, err := os.CreateTemp(destDir, "dest-*")
			assert.That(t, err, should.ErrLike(nil))
			_, err = destFile.WriteString("existing content")
			assert.That(t, err, should.ErrLike(nil))

			assert.That(t, CopyFile(srcFile.Name(), destFile.Name(), false), should.ErrLike(nil))
			content, err := os.ReadFile(destFile.Name())
			assert.That(t, err, should.ErrLike(nil))
			assert.That(t, string(content), should.Equal(fileContent))
		})
	})

	t.Run("symlink", func(t *testing.T) {
		symlink := srcFile.Name() + "_link"
		assert.That(t, os.Symlink(srcFile.Name(), symlink), should.ErrLike(nil))
		t.Run("follow symlink", func(t *testing.T) {
			destFile, err := os.CreateTemp(destDir, "dest-*")
			assert.That(t, err, should.ErrLike(nil))
			dest := destFile.Name()
			assert.That(t, os.Remove(dest), should.ErrLike(nil))

			assert.That(t, CopyFile(symlink, dest, true), should.ErrLike(nil))
			destInfo, err := os.Lstat(dest)
			assert.That(t, err, should.ErrLike(nil))
			assert.That(t, isSymlink(destInfo.Mode()), should.BeFalse)
			content, err := os.ReadFile(dest)
			assert.That(t, err, should.ErrLike(nil))
			assert.That(t, string(content), should.Equal(fileContent))
		})
		t.Run("not follow symlink", func(t *testing.T) {
			destFile, err := os.CreateTemp(destDir, "dest-*")
			assert.That(t, err, should.ErrLike(nil))
			dest := destFile.Name()
			assert.That(t, os.Remove(dest), should.ErrLike(nil))

			assert.That(t, CopyFile(symlink, dest, false), should.ErrLike(nil))
			destInfo, err := os.Lstat(dest)
			assert.That(t, err, should.ErrLike(nil))
			assert.That(t, isSymlink(destInfo.Mode()), should.BeTrue)
			resolved, err := os.Readlink(dest)
			assert.That(t, err, should.ErrLike(nil))
			assert.That(t, resolved, should.Equal(srcFile.Name()))
		})
	})

	t.Run("error if src does not exist", func(t *testing.T) {
		err := CopyFile(filepath.Join(srcDir, "nonexistent"), filepath.Join(destDir, "nonexistent"), false)
		assert.That(t, err, should.ErrLike(fs.ErrNotExist))
	})
	t.Run("error if src is a dir", func(t *testing.T) {
		src, err := os.MkdirTemp(srcDir, "")
		assert.That(t, err, should.ErrLike(nil))
		assert.That(t,
			CopyFile(src, filepath.Join(destDir, "foo"), false),
			should.ErrLike("is not a regular file"))
	})
	t.Run("error if dest is not a regular file", func(t *testing.T) {
		dest, err := os.MkdirTemp(destDir, "")
		assert.That(t, err, should.ErrLike(nil))
		assert.That(t,
			CopyFile(srcFile.Name(), dest, false),
			should.ErrLike("is not a regular file"))
	})
	t.Run("error if same file", func(t *testing.T) {
		assert.Loosely(t,
			CopyFile(srcFile.Name(), srcFile.Name(), false),
			should.ErrLike(ErrSameFile))
	})
}
