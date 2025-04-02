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
	"bufio"
	"bytes"
	"context"
	"io"
	"path"
	"strings"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/logging"
)

// prefetchMultiple ensures that the objects (of any type) in objectNames are
// fetched locally.
//
// If they are already locally present, this is a fast noop.
func (r *RepoCache) prefetchMultiple(ctx context.Context, objectNames []string) error {
	// Attempt 1:
	// You would hope that `cat-file --batch-check --buffer` would be sufficient
	// to efficiently fetch all these objects, but you would be incorrect (at
	// least as of git 2.48.1). Doing this will have `cat-file` serially issue
	// fetches for each individual object.
	//
	//   cmd := r.mkGitCmd(ctx, []string{
	//   	"cat-file", "--batch-check", "--buffer", "-Z"})
	//   buf := &bytes.Buffer{}
	//   for _, oid := range objectNames {
	//   	fmt.Fprintf(buf, "%s\x00", oid)
	//   }
	//   cmd.Stdin = buf
	//   return cmd.Run()

	// Attempt 2:
	// launch a separate `cat-file -e` for each object id from a pool :/...
	// But even this was quite slow.
	//
	//   grp, ctx := errgroup.WithContext(ctx)
	//   grp.SetLimit(2 * runtime.NumCPU())
	//   for _, oid := range objectNames {
	//   	grp.Go(func() error {
	//   		return r.git(ctx, "cat-file", "-e", oid)
	//   	})
	//   }
	//   return grp.Wait()

	// Attempt 3:
	//
	// Use cat-file to check which objects are missing, and then use `fetch` in
	// `--stdin` mode with negotiationAlgorithm set to noop. This will get fetch
	// to actually get a packfile with exactly the objects we need to fetch.
	//
	// This still has quite a bit of overhead for large repos like chromium/src,
	// however, taking about ~20s for a couple hundred objects.
	cmd := r.mkGitCmd(ctx, []string{"--no-lazy-fetch", "cat-file", `--batch-check="OK"`, "-Z"})
	cmd.Stdin = strings.NewReader(strings.Join(objectNames, "\x00") + "\x00")
	result, err := cmd.Output()
	if err != nil {
		return err
	}
	reader := bufio.NewReader(bytes.NewReader(result))
	// toFetch contains object names with trailing newlines
	toFetch := stringset.New(10)
	for {
		line, err := reader.ReadBytes(0)
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if bytes.HasSuffix(line, []byte(" missing\x00")) {
			// Unfortunately, cat-file regurgitates our original object names in this
			// case, which can be things like:
			//
			//   <commit>:path/to/blob
			//
			// For our fetch call below, we will need to have these resolved to
			// a concrete objectid, because `git fetch` will only negotiate in terms
			// of raw object hashes.
			//
			// TODO: Should we do this first?
			resolved, err := r.gitOutput(ctx, "rev-parse", string(line[:bytes.IndexByte(line, ' ')]))
			if err != nil {
				return err
			}
			toFetch.Add(string(resolved))
		}
	}

	if toFetch.Len() > 0 {
		// Joining toFetch yields a list of newline delimited object ids with
		// a trailing newline.
		fetchObjs := strings.Join(toFetch.ToSortedSlice(), "")
		logging.Debugf(ctx, "FETCHING: %+v", fetchObjs)

		// now fire off a single fetch to pull all of these hashes in.
		cmd = r.mkGitCmd(ctx, []string{
			"-c", "fetch.negotiationAlgorithm=noop",
			"fetch", "origin", "--no-tags", "--no-write-fetch-head", "--filter", "blob:none", "--stdin"})
		cmd.Stdin = strings.NewReader(fetchObjs)
		if err := cmd.Run(); err != nil {
			return err
		}
	}

	return nil
}

func (g *GitFetcher) Prefetch(ctx context.Context, pkgRelPath ...string) error {
	prefix := g.commit + ":"
	fullObjectIDs := make([]string, len(pkgRelPath))
	for i, relPath := range pkgRelPath {
		fullObjectIDs[i] = prefix + path.Join(g.pkgRoot, relPath)
	}
	return g.r.prefetchMultiple(ctx, fullObjectIDs)
}
