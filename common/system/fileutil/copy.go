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
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

// ErrSameFile is returned when src and dest are the same file.
var ErrSameFile = errors.New("src and dest are the same file")

// CopyFile copies the contents (no metadata) from src to dest.
//
// If src and dest are the same file, ErrSameFile will be returned. If dest
// already exists, it will be replaced. Only regular file excluding symlink
// can be copied by this function.
// If followSymlinks is false and src is a symbolic link, a new symbolic link
// will be created. Otherwise, copying the file src points to.
func CopyFile(src, dest string, followSymlinks bool) error {
	srcInfo, err := os.Lstat(src)
	switch {
	case err != nil:
		return err
	case isSymlink(srcInfo.Mode()) && followSymlinks:
		// using the filing pointing to as the new src
		if src, err = os.Readlink(src); err != nil {
			return err
		}
		if srcInfo, err = os.Stat(src); err != nil {
			return err
		}
	case isSymlink(srcInfo.Mode()):
		resolved, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(resolved, dest)
	case !srcInfo.Mode().IsRegular():
		return fmt.Errorf("src %s is not a regular file", src)
	}

	switch destInfo, err := os.Lstat(dest); {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	case os.SameFile(srcInfo, destInfo):
		return ErrSameFile
	case !destInfo.Mode().IsRegular():
		return fmt.Errorf("dest %s is not a regular file", src)
	}
	return copyFile(src, dest)
}

func isSymlink(fm fs.FileMode) bool {
	return fm&os.ModeSymlink == os.ModeSymlink
}

func copyFile(src, dest string) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = srcFile.Close() }()

	destFile, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer func() { _ = destFile.Close() }()
	_, err = io.Copy(destFile, srcFile)
	return err
}
