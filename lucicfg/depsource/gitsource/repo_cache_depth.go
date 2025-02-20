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
	"strconv"
)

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
