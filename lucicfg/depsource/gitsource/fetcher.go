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
	"fmt"
	"io"
	"path"
	"strconv"

	"go.chromium.org/luci/lucicfg/depsource"
)

func (c *Cache) Fetcher(url, ref, commit, rootPath string) (depsource.Fetcher, error) {
	remote, fetch_head, err := c.lsRemote(url, ref)

	// test if $commit is reachable from our copy of the remote ref
	ok, err := c.gitTest("--no-lazy-fetch", "merge-base", "--is-ancestor", commit, fetch_head)
	if err != nil {
		return nil, err
	}
	if !ok {
		// we are missing this commit, need to fetch it
		if err := c.git("fetch", "--depth", "1", remote, commit); err != nil {
			return nil, err
		}

		// Now we need all the commits between `commit` and `fetch_head`.

		// Parse the parent out of a singly-fetched commit (rev-parse does not work)
		parent, err := c.extractParent(commit)
		if err != nil {
			return nil, err
		}

		// Fetch everything except the parent of the target commit.
		if err := c.git("fetch", "--shallow-exclude", parent, remote); err != nil {
			return nil, err
		}
	}

	ret := &gitFetcher{c, remote, ref, commit, rootPath}
	return ret, nil
}

type gitFetcher struct {
	c        *Cache
	remote   string
	ref      string
	commit   string
	rootPath string
}

var _ depsource.Fetcher = (*gitFetcher)(nil)

func (g *gitFetcher) Read(pkgRelPath string) (io.ReadCloser, error) {
	if cleaned := path.Clean(pkgRelPath); pkgRelPath != cleaned {
		return nil, fmt.Errorf("pkgRelPath is not clean: %q (cleaned=%q)", pkgRelPath, cleaned)
	}
	data, err := g.c.catFile(g.commit, path.Join(g.rootPath, pkgRelPath))
	if err != nil {
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (g *gitFetcher) Depth() (int, error) {
	countStr, err := g.c.gitOutput("rev-list", "--count", fmt.Sprintf("%s...refs/remotes/%s/%s", g.commit, g.remote, g.ref))
	if err != nil {
		return 0, err
	}
	count, err := strconv.Atoi(countStr)
	return count, err
}
