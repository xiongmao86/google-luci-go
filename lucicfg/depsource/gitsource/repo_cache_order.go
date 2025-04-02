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
	"fmt"
	"slices"
	"time"
)

func (g *RepoCache) isAncestor(ctx context.Context, a, b string) bool {
	ok, err := g.gitTest(ctx, "--no-lazy-fetch", "merge-base", "--is-ancestor", a, b)
	if err != nil || !ok {
		return false
	}
	return true
}

func (g *RepoCache) Order(ctx context.Context, ref string, commits []string) ([]string, error) {
	if err := g.prefetchMultiple(ctx, commits); err != nil {
		return nil, err
	}

	parsed := make(map[string]Commit, len(commits))
	for _, commit := range commits {
		var err error
		parsed[commit], err = g.batchProc.catFileCommit(ctx, commit)
		if err != nil {
			return nil, err
		}
	}

	// find oldest time among them
	var oldestTs time.Time
	cmpTime := func(ts time.Time) {
		if ts.IsZero() {
			return
		}

		if oldestTs.IsZero() {
			oldestTs = ts
		} else if ts.Before(oldestTs) {
			oldestTs = ts
		}
	}

	var unreachable []string

	for _, commit := range commits {
		// already reachable, ignore it.
		if g.isAncestor(ctx, commit, ref) {
			continue
		}
		unreachable = append(unreachable, commit)
		cmpTime(parsed[commit].CommitterTime)
		cmpTime(parsed[commit].AuthorTime)
	}

	if !oldestTs.IsZero() {
		args := []string{"fetch", "--filter", "blob:none"}
		args = append(args, "--shallow-since", oldestTs.Add(-time.Hour).Format(time.RFC3339))
		args = append(args, "origin", ref)
		if err := g.git(ctx, args...); err != nil {
			return nil, err
		}

		for _, commit := range unreachable {
			if !g.isAncestor(ctx, commit, ref) {
				return nil, fmt.Errorf("unable to reach %q from %q, even after fetch", ref, commit)
			}
		}
	}

	ret := slices.Clone(commits)
	// sort by ancestry, then by commit time, then by author time
	slices.SortFunc(ret, func(a, b string) int {
		if a == b {
			return 0
		}
		if g.isAncestor(ctx, a, b) {
			return -1
		}
		if g.isAncestor(ctx, b, a) {
			return 1
		}
		ap, bp := parsed[a], parsed[b]
		ret := ap.CommitterTime.Compare(bp.CommitterTime)
		if ret == 0 {
			ret = ap.AuthorTime.Compare(bp.AuthorTime)
		}
		return ret
	})

	return ret, nil
}
