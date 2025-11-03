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

package gitilessource

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"go.chromium.org/luci/auth"
	"go.chromium.org/luci/common/api/gitiles"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	gitilespb "go.chromium.org/luci/common/proto/gitiles"
	"go.chromium.org/luci/hardcoded/chromeinfra"

	"go.chromium.org/luci/lucicfg/pkg/source"
)

// cache maintains all state related to an on-disk cache for one or more
// gitiles repoCache's.
//
// This is safe to use from multiple goroutines or processes.
//
// Because of the way that git promisors work, we need to keep a separate bare
// repo for each remote - specifically, if you configure multiple promisors in
// the same repo, git will assume that ALL of them potentially have a view of
// the whole repo content, and will ask each of them, in the order they appear
// in gitconfig, for missing objects.
//
// We expect to have multiple, unrelated, remotes, so we need to keep it
// separated.
type cache struct {
	cacheRoot         string
	perRepoMaxEntries int

	repos   map[string]source.RepoCache
	reposMu sync.RWMutex

	fallback source.Cache
}

// Returns a gitiles client which can
func (c *cache) getWorkingGitilesClientFor(ctx context.Context, url string) (gitilespb.GitilesClient, string, error) {
	host, project, err := gitiles.ParseRepoURL(url)
	if err != nil {
		return nil, "", err
	}
	opts := chromeinfra.DefaultAuthOptions()
	opts.Scopes = append(opts.Scopes, gitiles.OAuthScope)
	authn := auth.NewAuthenticator(ctx, auth.SilentLogin, opts)
	useAuth := true
	httpClient, err := authn.Client()
	if err != nil {
		logging.Debugf(ctx, "failed to make client w/ gerritcodereview scope: %s", err)
		logging.Debugf(ctx, "trying no-auth")
		httpClient = http.DefaultClient
		useAuth = false
	}
	client, err := gitiles.NewRESTClient(httpClient, host, useAuth)
	if err != nil {
		return nil, "", err
	}

	_, err = client.Log(ctx, &gitilespb.LogRequest{
		Project:            project,
		Committish:         "HEAD",
		ExcludeAncestorsOf: "HEAD~",
	})
	if err != nil {
		return nil, "", errors.Fmt("unable to resolve HEAD: %w", err)
	}

	logging.Debugf(ctx, "gitilessource enabled for host=%q project=%q", host, project)
	return client, project, nil
}

func (c *cache) ForRepo(ctx context.Context, url string) (source.RepoCache, error) {
	c.reposMu.RLock()
	cur := c.repos[url]
	c.reposMu.RUnlock()
	if cur != nil {
		return cur, nil
	}

	c.reposMu.Lock()
	defer c.reposMu.Unlock()

	if cur := c.repos[url]; cur != nil {
		return cur, nil
	}

	gitilesClient, project, err := c.getWorkingGitilesClientFor(ctx, url)
	if err != nil && c.fallback != nil {
		logging.Infof(ctx, "failed to get gitiles client for %q: %s", url, err)
		logging.Infof(ctx, "falling back to: %v", c.fallback)
		ret, err := c.fallback.ForRepo(ctx, url)
		if err != nil {
			return nil, err
		}
		c.repos[url] = ret
		return ret, nil
	}
	if err != nil {
		return nil, err
	}

	h := sha256.New()
	io.WriteString(h, url)
	id := base64.RawURLEncoding.EncodeToString(h.Sum(nil))

	ret, err := newRepoCache(gitilesClient, project, filepath.Join(c.cacheRoot, id))
	if err != nil {
		return nil, err
	}

	c.repos[url] = ret
	return ret, nil
}

func (c *cache) Shutdown() {
	for _, repo := range c.repos {
		if myRepoCache, ok := repo.(*repoCache); ok {
			myRepoCache.prune(c.perRepoMaxEntries)
		}
	}

	c.fallback.Shutdown()
}

// The gitiles cache will keep this many commits under _gitiles.
const DefaultPerRepoMaxEntries = 10

// New initializes a new cache in the path `cacheRoot`.
//
// `cacheRoot` should be a possibly empty (possibly missing) directory.
// The Cache will write a new subdirectory for each ForRepo call with a unique
// url.
//
// `perRepoMaxEntries` indicates how many cache entries this will preserve for
// a given target repo. If <= 0, defaults to DefaultPerRepoMaxEntries.
//
// `fallback` is required because not all git sources can support gitiles
// prefetching.
func New(cacheRoot string, perRepoMaxEntries int, fallback source.Cache) (source.Cache, error) {
	if !filepath.IsAbs(cacheRoot) {
		return nil, fmt.Errorf("cacheRoot is not absolute: %q", cacheRoot)
	}
	if cleaned := filepath.Clean(cacheRoot); cacheRoot != cleaned {
		return nil, fmt.Errorf("cacheRoot is not clean: %q (cleaned=%q)", cacheRoot, cleaned)
	}
	if perRepoMaxEntries <= 0 {
		perRepoMaxEntries = DefaultPerRepoMaxEntries
	}
	return &cache{
		cacheRoot:         cacheRoot,
		perRepoMaxEntries: perRepoMaxEntries,
		fallback:          fallback,
		repos:             map[string]source.RepoCache{},
	}, os.MkdirAll(cacheRoot, 0755)
}
