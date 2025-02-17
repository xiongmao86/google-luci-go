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
	"io"
	"path"
	"strconv"
	"sync"

	"go.chromium.org/luci/lucicfg/depsource"
)

func (c *RepoCache) Fetcher(ctx context.Context, ref, commit, rootPath string, prefetch func(kind ObjectKind, pkgRelPath string) bool) (*GitFetcher, error) {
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

	ret := &GitFetcher{
		c:        c,
		ref:      ref,
		commit:   commit,
		rootPath: rootPath,
	}
	if prefetch != nil {
		ret.ensurePrefetch = sync.OnceFunc(func() {
			tree, err := c.catFileTreeRecursive(ctx, commit, rootPath)
			if err != nil {
				return
			}

			var hashes []string

			for name, entry := range tree {
				if prefetch(entry.kind, name) {
					hashes = append(hashes, entry.hash)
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
	rootPath       string
}

var _ interface {
	depsource.Fetcher
	depsource.Depther
} = (*GitFetcher)(nil)

func (g *GitFetcher) Read(ctx context.Context, pkgRelPath string) (io.ReadCloser, error) {
	g.ensurePrefetch()

	if cleaned := path.Clean(pkgRelPath); pkgRelPath != cleaned {
		return nil, fmt.Errorf("pkgRelPath is not clean: %q (cleaned=%q)", pkgRelPath, cleaned)
	}

	data, err := g.c.catFileBlob(ctx, g.commit, path.Join(g.rootPath, pkgRelPath))
	if err != nil {
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (g *GitFetcher) Prefetch(ctx context.Context, pkgRelPath ...string) error {
	prefix := g.commit + ":"
	fullObjectIDs := make([]string, len(pkgRelPath))
	for i, relPath := range pkgRelPath {
		fullObjectIDs[i] = prefix + path.Join(g.rootPath, relPath)
	}
	return g.c.prefetchMultiple(ctx, fullObjectIDs)
}

func (g *GitFetcher) Depth(ctx context.Context) (int64, error) {
	ok, err := g.c.gitTest(ctx, "--no-lazy-fetch", "merge-base", "--is-ancestor", g.commit, g.ref)
	if err != nil {
		return 0, err
	}
	if !ok {
		// we need to fetch the missing history
		parent, err := g.c.extractParent(ctx, g.commit)
		if err != nil {
			return 0, err
		}
		head, err := g.c.lsRemote(ctx, g.ref)
		if err != nil {
			return 0, err
		}
		if err = g.c.git(ctx, "fetch", "--shallow-exclude", parent, "--filter=tree:0", "origin", fmt.Sprintf("+%s:%s", head, g.ref)); err != nil {
			return 0, err
		}
	}
	count, err := g.c.gitOutput(ctx, "--no-lazy-fetch", "rev-list", "--first-parent", fmt.Sprintf("%s..%s", g.commit, g.ref), "--count")
	if err != nil {
		return 0, err
	}

	return strconv.ParseInt(string(count[:len(count)-1]), 10, 64)
}
