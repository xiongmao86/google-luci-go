// Copyright 2025 The LUCI Authors.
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

package gitsource

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"

	"go.chromium.org/luci/lucicfg/depsource"
)

// Fetcher returns a new GitFetcher pinned to the given ref, commit, and
// pkgRoot in this repo.
//
// `ref` must be in the form `refs/*`, and must contain `commit`. If a ref is
// provided which does not contain `commit`, this returns ErrMissingObject.
//
// `commit` must be a full git commit id as hex.
//
// `pkgRoot` is the subdirectory within this commit that arguments to Read are
// relative to. If this is "", it means that the pkgRelPath's are relative to
// the root of the commit.
//
// If `prefetch` is provided, it will be called once for each entry in the git
// tree corresponding to `commit` which is contained within `pkgRoot`. If this
// returns `true`, then the indicated object will be added to a list of prefetch
// objects and fetched before this function returns. If this returns `false` for
// a TreeKind entry, traversing that entire subtree will be skipped.
func (r *RepoCache) Fetcher(ctx context.Context, ref, commit, pkgRoot string, prefetch func(kind ObjectKind, pkgRelPath string) bool) (*GitFetcher, error) {
	if r.repoRoot == "" {
		return nil, errors.New("gitsource.Cache must be constructed with gitsource.New")
	}

	// test if $commit *and its trees* is in our repo
	_, err := r.batchProc.catFileTree(ctx, commit, "")
	if err != nil {
		if !errors.Is(err, ErrMissingObject) {
			return nil, err
		}
		// Fetch it
		output, err := r.gitCombinedOutput(ctx, "fetch", "--depth", "1", "origin", commit)
		if err != nil {
			// If the remote doesn't understand what we want to fetch, return
			// ErrMissingObject immediately.
			if bytes.Contains(output, []byte("not our ref")) {
				err = ErrMissingObject
			}
			return nil, err
		}
	}

	if pkgRoot != "" {
		if cleaned := path.Clean(pkgRoot); cleaned != pkgRoot {
			return nil, fmt.Errorf("pkgRoot is not clean: %q (cleaned: %q)", pkgRoot, cleaned)
		}
	}

	// pkgRoot does not end with a "/" unless it is literally "/"
	// pkgRoot of "." is a bad way to spell ""
	if pkgRoot == "." || pkgRoot == "/" {
		pkgRoot = ""
	}

	ret := &GitFetcher{
		r:       r,
		ref:     ref,
		commit:  commit,
		pkgRoot: pkgRoot,
	}
	if prefetch != nil {
		var hashes []string
		trimOffset := len(pkgRoot)
		if trimOffset > 1 {
			// account for slash
			trimOffset++
		}
		err := r.batchProc.catFileTreeWalk(ctx, commit, pkgRoot, nil, func(repoRelPath string, dirContent tree) error {
			for name, entry := range dirContent {
				if prefetch(entry.kind, path.Join(repoRelPath, name)[trimOffset:]) {
					hashes = append(hashes, entry.hash)
				} else if entry.kind == TreeKind {
					delete(dirContent, name)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}

		if len(hashes) > 0 {
			if err = r.prefetchMultiple(ctx, hashes); err != nil {
				return nil, err
			}
		}
	}

	return ret, nil
}

type GitFetcher struct {
	r       *RepoCache
	ref     string
	commit  string
	pkgRoot string
}

var _ depsource.Fetcher = (*GitFetcher)(nil)
