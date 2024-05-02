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

package reauth

import (
	"context"
	"net/http"

	"go.chromium.org/luci/common/api/gerrit"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/git/creds"
	"go.chromium.org/luci/common/logging"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
)

type CheckResult struct {
	Host    string // Gerrit host for the result
	Project string // Project/repo for the result

	// Specific ref in repo that the result applies to.
	// Optional; if missing, result applies to all refs in project.
	Ref string

	// Whether a RAPT is needed to upload to this project/ref.
	NeedsRAPT bool

	// Whether the request included a valid RAPT.
	HasValidRAPT bool
}

// ErrResultMissing is returned by [ResultCache] if requested result
// is missing from the cache.
var ErrResultMissing = errors.New("ReAuth result missing from cache")

// A ResultCache caches [CheckResult] for [GerritChecker].
//
// Expiry details are delegated to the implementation.
type ResultCache interface {
	// Put puts a [CheckResult] into the cache.
	// The caller retains ownership of the result object after
	// this method returns.
	Put(context.Context, *CheckResult) error
	// GetForProject gets a [CheckResult] for the Gerrit project if
	// available in the cache.  The caller has ownership of the
	// returned result.  Should return [ErrResultMissing] if the
	// result is not cached.
	GetForProject(ctx context.Context, host, project string) (*CheckResult, error)
}

// A GerritChecker checks whether ReAuth is needed for a Gerrit repo.
type GerritChecker struct {
	cache ResultCache
}

func NewGerritChecker(cache ResultCache) *GerritChecker {
	if cache == nil {
		panic("nil result cache passed")
	}
	return &GerritChecker{
		cache: cache,
	}
}

// Check checks whether the user needs ReAuth for a Gerrit repo.
//
// The HTTP client should be authenticated with OAuth credentials with
// Gerrit and ReAuth scopes.
func (c *GerritChecker) Check(ctx context.Context, hc *http.Client, attrs *creds.Attrs) (*CheckResult, error) {
	host := attrs.Host
	project := attrs.Path
	r, err := c.cache.GetForProject(ctx, host, project)
	if err == nil {
		return r, nil
	}
	if !errors.Is(err, ErrResultMissing) {
		return nil, errors.Annotate(err, "check Gerrit ReAuth").Err()
	}
	r, err = checkGerritProject(ctx, hc, host, project)
	if err != nil {
		return nil, errors.Annotate(err, "check Gerrit ReAuth").Err()
	}
	if err := c.cache.Put(ctx, r); err != nil {
		logging.Get(ctx).Warningf("Error caching ReAuth check result: %s", err)
	}
	return r, nil
}

// supportedHosts contains Gerrit hosts that support ReAuth and the "Check Rapt" API.
//
// Used to short circuit checks.
var supportedHosts = map[string]bool{
	"chromium.googlesource.com": true,
}

// checkGerritProject checks whether the user needs ReAuth for a
// Gerrit project (repo).
//
// The HTTP client should be authenticated with OAuth credentials with
// Gerrit and ReAuth scopes.
//
// This does not cache the check result.  Prefer using [GerritChecker] which caches.
func checkGerritProject(ctx context.Context, c *http.Client, host, project string) (*CheckResult, error) {
	res := CheckResult{
		Host:    host,
		Project: project,
	}
	if !supportedHosts[res.Host] {
		// Unsupported hosts never need ReAuth.
		return &res, nil
	}
	gc, err := gerrit.NewRESTClient(c, res.Host, true)
	if err != nil {
		return nil, err
	}
	resp, err := gc.CheckRapt(ctx, &gerritpb.CheckRaptRequest{Project: res.Project})
	if err != nil {
		return nil, err
	}
	res.NeedsRAPT = resp.GetRaptRequired()
	res.HasValidRAPT = resp.GetHasValidRapt()
	return &res, nil
}

// A MemResultCache caches ReAuth check results in memory.
type MemResultCache struct {
	results []*CheckResult
}

func (c *MemResultCache) Put(ctx context.Context, r *CheckResult) error {
	copy := *r
	c.results = append(c.results, &copy)
	return nil
}

func (c *MemResultCache) GetForProject(ctx context.Context, host, project string) (*CheckResult, error) {
	var latest *CheckResult
	for _, r := range c.results {
		if r.Host == host && r.Project == project {
			copy := *r
			latest = &copy
		}
	}
	if latest != nil {
		return latest, nil
	}
	return nil, ErrResultMissing
}

// A DiskResultCache caches ReAuth check results in memory.
type DiskResultCache struct {
	cacheDir string
}

func NewDiskResultCache(dir string) (*DiskResultCache, error) {

}

func (c *DiskResultCache) Put(ctx context.Context, r *CheckResult) error {
	// TODO: Implement disk caching. Placeholder.
	return nil
}

func (c *DiskResultCache) GetForProject(ctx context.Context, host, project string) (*CheckResult, error) {
	// TODO: Implement disk caching. Placeholder.
	return nil, ErrResultMissing
}
