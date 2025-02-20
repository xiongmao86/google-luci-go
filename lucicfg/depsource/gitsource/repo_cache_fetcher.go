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
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"

	"go.chromium.org/luci/lucicfg/depsource"
)

// Fetcher returns a new GitFetcher pinned to the given ref, commit, and
// pkgRoot in this repo.
//
// `ref` must be in the form `refs/*`, and must contain `commit`. If a ref is
// provided which does not contain `commit`, the state is undefined (and you may
// find operations on the returned GitFetcher to be extremely slow and generate
// enormous amounts of cache data).
//
// `commit` must be a full git commit id as hex.
//
// `pkgRoot` is the subdirectory within this commit that arguments to Read are
// relative to. If this is "", it means that the pkgRelPath's are relative to
// the root of the commit.
//
// If `prefetch` is provided, it will be called once for each non-tree entry in
// the git tree corresponding to `commit` which is contained within `pkgRoot`.
// If this returns `true`, then the indicated object will be added to a list of
// prefetch objects and fetched at the time of the first Read call.
func (c *RepoCache) Fetcher(ctx context.Context, ref, commit, pkgRoot string, prefetch func(kind ObjectKind, pkgRelPath string) bool) (*GitFetcher, error) {
	if c.repoRoot == "" {
		return nil, errors.New("gitsource.Cache must be constructed with gitsource.New")
	}

	// test if $commit is in our repo
	ok, err := c.gitTest(ctx, "--no-lazy-fetch", "cat-file", "-e", commit)
	if err != nil {
		return nil, err
	}
	if !ok {
		// Fetch it
		if err := c.git(ctx, "fetch", "--depth", "1", "origin", commit); err != nil {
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
		c:       c,
		ref:     ref,
		commit:  commit,
		pkgRoot: pkgRoot,
	}
	if prefetch != nil {
		ret.ensurePrefetch = sync.OnceFunc(func() {
			tree, err := c.catFileTreeRecursive(ctx, commit, pkgRoot)
			if err != nil {
				return
			}

			var hashes []string

			searchPrefix := ""
			if pkgRoot != "" {
				searchPrefix = pkgRoot + "/"
			}

			for name, entry := range tree {
				if entry.kind == TreeKind {
					continue
				}
				if strings.HasPrefix(name, searchPrefix) {
					if prefetch(entry.kind, name[len(searchPrefix):]) {
						hashes = append(hashes, entry.hash)
					}
				}
			}

			if len(hashes) > 0 {
				c.prefetchMultiple(ctx, hashes)
			}
		})
	} else {
		ret.ensurePrefetch = func() {}
	}

	return ret, nil
}

type GitFetcher struct {
	c              *RepoCache
	ensurePrefetch func()
	ref            string
	commit         string
	pkgRoot        string
}

var _ interface {
	depsource.Fetcher
	depsource.Depther
} = (*GitFetcher)(nil)
