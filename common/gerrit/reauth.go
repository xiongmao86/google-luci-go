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

package gerrit

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"go.chromium.org/luci/common/api/gerrit"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/git/creds"
	"go.chromium.org/luci/common/logging"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
	"go.chromium.org/luci/common/system/oscompat"
)

type ReAuthCheckResult struct {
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

// ErrResultMissing is returned if requested result is missing.
var ErrResultMissing = errors.New("Result missing from cache")

// A ReAuthResultCache caches [ReAuthCheckResult] for [ReAuthChecker].
//
// Expiry details are delegated to the implementation.
type ReAuthResultCache interface {
	// Put puts a [ReAuthCheckResult] into the cache.
	// The caller retains ownership of the result object after
	// this method returns.
	Put(context.Context, *ReAuthCheckResult) error

	// GetForProject gets a [ReAuthCheckResult] for the Gerrit project
	// if available in the cache.  The caller has ownership of the
	// returned result.
	//
	// Returns [ErrResultMissing] if the result is not cached.
	GetForProject(ctx context.Context, host, project string) (*ReAuthCheckResult, error)

	// Flush persists cache changes, if any.
	Flush(context.Context) error
}

// A ReAuthChecker checks whether ReAuth is needed for a Gerrit repo.
//
// This keeps a cache as ReAuth requirements don't change often.
type ReAuthChecker struct {
	client *http.Client
	cache  ReAuthResultCache
}

// NewReAuthChecker returns a [ReAuthChecker].
//
// The HTTP client should be authenticated with OAuth credentials with
// Gerrit and ReAuth scopes.  It is used to call the Gerrit ReAuth check API.
func NewReAuthChecker(client *http.Client, cache ReAuthResultCache) *ReAuthChecker {
	if cache == nil {
		panic("nil result cache passed")
	}
	return &ReAuthChecker{
		client: client,
		cache:  cache,
	}
}

// Check checks whether the user needs ReAuth for a Gerrit repo.
//
// Note that the HasValidRAPT field is unreliable as a cached result might be returned.
func (c *ReAuthChecker) Check(ctx context.Context, attrs *creds.Attrs) (*ReAuthCheckResult, error) {
	host := attrs.Host
	project := attrs.Path
	r, err := c.cache.GetForProject(ctx, host, project)
	if err == nil {
		return r, nil
	}
	if !errors.Is(err, ErrResultMissing) {
		return nil, errors.Annotate(err, "check Gerrit ReAuth").Err()
	}
	r, err = checkProjectReAuth(ctx, c.client, host, project)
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

// checkProjectReAuth checks whether the user needs ReAuth for a
// Gerrit project (repo).
//
// The HTTP client should be authenticated with OAuth credentials with
// Gerrit and ReAuth scopes.
//
// This does not cache the check result.  Prefer using [ReAuthChecker] which caches.
func checkProjectReAuth(ctx context.Context, c *http.Client, host, project string) (*ReAuthCheckResult, error) {
	res := ReAuthCheckResult{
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
	results []*ReAuthCheckResult
}

func (c *MemResultCache) Put(ctx context.Context, r *ReAuthCheckResult) error {
	copy := *r
	c.results = append(c.results, &copy)
	return nil
}

func (c *MemResultCache) GetForProject(ctx context.Context, host, project string) (*ReAuthCheckResult, error) {
	var latest *ReAuthCheckResult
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

func (c *MemResultCache) Flush(ctx context.Context) error {
	return nil
}

// A DiskResultCache caches ReAuth check results on disk.
//
// This is a relatively simple implementation, as it doesn't need to
// be more sophisticated.
//
// The cache is read and pruned in [NewDiskResultCache], and flushed
// manually.  This can lead to competition between concurrent
// processes, but it is fine if one process overwrites another.
type DiskResultCache struct {
	cacheDir string
	results  []*cachedResult
}

// cachedResult embeds CheckResult and adds a timestamp.
type cachedResult struct {
	ReAuthCheckResult
	Timestamp time.Time `json:"timestamp"`
}

const resultCacheFilename = "reauth-results-cache.jsonl"
const resultCacheLifetime = time.Hour * 24 * 30

func NewDiskResultCache(ctx context.Context, dir string) (*DiskResultCache, error) {
	c := &DiskResultCache{
		cacheDir: dir,
	}
	if err := c.load(ctx); err != nil {
		return nil, errors.Annotate(err, "new DiskResultCache").Err()
	}
	return c, nil
}

func (c *DiskResultCache) cacheFile() string {
	return filepath.Join(c.cacheDir, resultCacheFilename)
}

func (c *DiskResultCache) load(ctx context.Context) error {
	f, err := oscompat.OpenSharedDelete(c.cacheFile())
	if os.IsNotExist(err) {
		// File doesn't exist, start with an empty cache.
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close() //nolint: errcheck

	scanner := bufio.NewScanner(f)
	now := time.Now()
	for scanner.Scan() {
		var cr cachedResult
		if err := json.Unmarshal(scanner.Bytes(), &cr); err != nil {
			logging.Get(ctx).Warningf("Failed to unmarshal ReAuth result cache entry: %v", err)
			continue
		}
		if now.Before(cr.Timestamp.Add(resultCacheLifetime)) {
			c.results = append(c.results, &cr)
		}
	}
	return scanner.Err()
}

func (c *DiskResultCache) Put(ctx context.Context, r *ReAuthCheckResult) error {
	cr := &cachedResult{
		ReAuthCheckResult: *r,
		Timestamp:         time.Now(),
	}
	c.results = append(c.results, cr)
	return nil
}

func (c *DiskResultCache) GetForProject(ctx context.Context, host, project string) (*ReAuthCheckResult, error) {
	var latest *ReAuthCheckResult
	for _, r := range c.results {
		if r.Host == host && r.Project == project {
			copy := r.ReAuthCheckResult
			latest = &copy
		}
	}
	if latest != nil {
		return latest, nil
	}
	return nil, ErrResultMissing
}

func (c *DiskResultCache) Flush(ctx context.Context) error {
	f, err := os.CreateTemp(c.cacheDir, "reauth-results-cache.*.jsonl")
	if err != nil {
		return errors.Annotate(err, "DiskResultCache flush").Err()
	}
	defer f.Close() //nolint:errcheck

	w := bufio.NewWriter(f)
	e := json.NewEncoder(w)

	for _, r := range c.results {
		if err := e.Encode(r); err != nil {
			return errors.Annotate(err, "DiskResultCache flush").Err()
		}
	}
	if err := w.Flush(); err != nil {
		return errors.Annotate(err, "DiskResultCache flush").Err()
	}
	if err := f.Close(); err != nil {
		return errors.Annotate(err, "DiskResultCache flush").Err()
	}
	if err := os.Rename(f.Name(), c.cacheFile()); err != nil {
		return errors.Annotate(err, "DiskResultCache flush").Err()
	}
	return nil

}
