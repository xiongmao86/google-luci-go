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
	"io/fs"
	"os"
	"path/filepath"
)

// CopyTreeOpts describes to options of `CopyTree` function.
type CopyTreeOpts struct {
	// FollowSymlinks specifies whether to follow the symlinks during copy.
	//
	// if true, the linked files will be copied to the new tree. Otherwise, the
	// same symbolic link will be created in the new tree.
	FollowSymlinks bool

	// Ignore decides whether a file or directory should ignored during copy.
	//
	// If a directory is ignored, every file or sub-directory under this
	// directory will not be copied
	// If ignore is nil, everything will be copied.
	Ignore func(path string, d fs.DirEntry) bool
}

// DefaultCopyTreeOpts returns default options for CopyTree.
func DefaultCopyTreeOpts() *CopyTreeOpts {
	return &CopyTreeOpts{
		FollowSymlinks: false,
		Ignore:         nil,
	}
}

// CopyTree recursively copies the directory tree rooted at src to dest.
//
// All intermediate directories needed to contain dest will also be created by
// default. File content and permission will be copied.
func CopyTree(src, dest string, opts *CopyTreeOpts) error {
	srcInfo, err := os.Stat(src)
	switch {
	case err != nil:
		return err
	case !srcInfo.IsDir():
		return fmt.Errorf("src %s is not a directory", src)
	}

	switch _, err := os.Stat(dest); {
	case errors.Is(err, fs.ErrNotExist):
		if err := os.MkdirAll(dest, srcInfo.Mode()); err != nil {
			return err
		}
	case err != nil:
		return err
	}

	if opts == nil {
		opts = DefaultCopyTreeOpts()
	}

	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if opts.Ignore != nil && opts.Ignore(path, d) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		relPath, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		switch dest := filepath.Join(dest, relPath); {
		case d.IsDir():
			info, err := d.Info()
			if err != nil {
				return err
			}
			return os.MkdirAll(dest, info.Mode())
		case isSymlink(d.Type()) && opts.FollowSymlinks:
			if _, err := Copy(path, dest, true); err != nil {
				return err
			}
		case isSymlink(d.Type()):
			resolved, err := os.Readlink(path)
			if err != nil {
				return err
			}
			if err := os.Symlink(resolved, dest); err != nil {
				return err
			}
		case !d.Type().IsRegular():
			return fmt.Errorf("can not copy non-regular file %s", path)
		default:
			if _, err := Copy(path, dest, false); err != nil {
				return err
			}
		}
		return nil
	})
}
