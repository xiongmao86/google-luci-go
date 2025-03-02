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
	"maps"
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

func (g *RepoCache) Order(ctx context.Context, ref string, commits map[string]time.Time) ([]string, error) {
	commits = maps.Clone(commits)

	missing := []string{}
	foundNoTime := map[string]struct{}{}
	found := map[string]time.Time{}
	for commitID, hintTime := range commits {
		commit, err := g.batchProc.catFileCommit(ctx, commitID)
		if err != nil {
			if errors.Is(err, errMissingObject) {
				missing = append(missing, commitID)
			} else {
				return nil, err
			}
		}
		ts := hintTime
		if !commit.CommitterTime.IsZero() {
			ts = commit.CommitterTime
		}
		if ts.IsZero() {
			foundNoTime[commitID] = struct{}{}
		} else {
			found[commitID] = ts
		}
	}

	if len(missing) > 0 {
		// prefetch all the missing commits
		if err := g.prefetchMultiple(ctx, missing); err != nil {
			return nil, err
		}

		for _, commitID := range missing {
			commit, err := g.batchProc.catFileCommit(ctx, commitID)
			if err != nil {
				return nil, err
			}
			ts := commit.CommitterTime
			if ts.IsZero() {
				return nil, fmt.Errorf("commit %q is missing commit time", commitID)
			} else {
				found[commitID] = ts
			}
		}
	}

	// everything is found now, now fetch a full, treeless history to include the
	// oldest of these. HOPEFULLY, commit times are linear, and we only need to do
	// this once, but it's possible that we may need to do this more than once.
	ret := slices.Collect(maps.Keys(found))
	slices.SortFunc(ret, func(a, b string) int {
		return found[a].Compare(found[b])
	})

	for _, commit := range ret {
		c, err := g.batchProc.catFileCommit(ctx, commit)
		if err != nil {
			return nil, err
		}

		if !g.isAncestor(ctx, commit, ref) {
			args := []string{"fetch", "--filter", "tree:0"}
			for _, p := range c.Parents {
				args = append(args, "--shallow-exclude", p)
			}
			args = append(args, "origin", ref)
			if err := g.git(ctx, args...); err != nil {
				return nil, err
			}

			if !g.isAncestor(ctx, commit, ref) {
				return nil, fmt.Errorf("unable to reach %q from %q, even after fetch", ref, commit)
			}
		}
	}

	// Ok, now all commits in ret can reach ref, and are ordered by commit time.
	// Finally, order them by `isAncestor`.
	//
	// If two commits are not ancestors of each other, their commit times will be
	// used as a tie-breaker.
	slices.SortFunc(ret, func(a, b string) int {
		if g.isAncestor(ctx, a, b) {
			return -1
		}
		if g.isAncestor(ctx, b, a) {
			return 1
		}
		return found[a].Compare(found[b])
	})

	return ret, nil
}
