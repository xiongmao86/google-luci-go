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

package pkg

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"go.chromium.org/luci/common/errors"
)

// PinnedVersion is a version placeholder that is used only by the root package
// and its local dependencies and it means "use the exact same revision as the
// root package".
//
// When loading packages from disk, we don't really know they real revision.
// We could ask the local git repo, but it will often return some local revision
// not comparable with anything checked in. Essentially local dependencies
// exists at some indeterminable "virtual" version not comparable with any other
// remote version (and consequently this version can't participate in
// the Minimal Version Selection algorithm). "@pinned" represents such
// a version.
//
// Also, when doing Minimal Version Selection, there's a potential edge case of
// some remote dependency depending back on a root-local dependency. It is not
// clear what is the expected behavior in that case. As already mentioned we
// generally can't compare the local version to the requested remote version
// (to pick the most recent one). Arbitrarily deciding the local version is
// automatically "the most recent" can potentially violate version constraints
// (if this local version actually happens to be quite ancient).
//
// For now this edge case is forbidden and encountering with evaluating
// dependencies it will result in an error.
//
// Finally, when loading a root package from some remote storage, even if we
// know its correct (i.e. comparable) version, we still must preserve the exact
// same logic of handling of root-local dependencies. Otherwise executions that
// use a local disk and executions that use a remote storage will differ, even
// when the actual inputs are identical. For that reason we use "@pinned" for
// root-local packages even when the root is actually remote and has a known
// comparable revision.
const PinnedVersion = "@pinned"

// RepoKey identifies a repository.
//
// It is either a remote repository or a local root package repository (which
// is essentially equivalent to a local disk: the local repository can't
// generally compare versions).
type RepoKey struct {
	// Root is true for the local root repo (we assume we don't know what it is).
	Root bool
	// Host is a googlesource host of this package or "" for local root repo.
	Host string
	// Repo is the repository name on the host or "" for local root repo.
	Repo string
	// Ref is a git ref in the repository or "" for local root repo.
	Ref string
}

// String returns the representation of RepoKey for error messages and logs.
func (k RepoKey) String() string {
	if k.Root {
		return "the root package repository"
	}
	return fmt.Sprintf("https://%s.googlesource.com/%s/+/%s", k.Host, k.Repo, k.Ref)
}

// RepoManager knows how to work with repositories to fetch package files.
type RepoManager interface {
	// Repo returns a representation of the given repository.
	//
	// Calling Repo with some repoKey twice should produce the exact same Repo
	// instance.
	Repo(ctx context.Context, repoKey RepoKey) (Repo, error)
}

// Repo is a representation of a repository (all revisions of some ref at once).
//
// All paths are slash-separated and relative to the repository root.
type Repo interface {
	// RepoKey identifies this particular repository.
	RepoKey() RepoKey
	// PickMostRecent returns the most recent version from the given list.
	PickMostRecent(ctx context.Context, vers []string) (string, error)
	// Prefetch asks the repo to prefetch files matching the filter.
	Prefetch(ctx context.Context, rev string, pathFilter func(p string) bool) error
	// Fetch fetches the given file at the given revision.
	Fetch(ctx context.Context, rev, path string) ([]byte, error)
}

// ErroringRepoManager implements RepoManager by returning errors.
type ErroringRepoManager struct {
	// Error will be wrapped and returned.
	Error error
}

// Repo is a part of RepoManager interface.
func (rm *ErroringRepoManager) Repo(ctx context.Context, repoKey RepoKey) (Repo, error) {
	if rm.Error == nil {
		panic("error should not be nil")
	}
	return nil, errors.Annotate(rm.Error, "repo %s", repoKey).Err()
}

// PreconfiguredRepoManager uses an existing static set of Repo instances with
// a RepoManager to use as a fallback to find other repos.
type PreconfiguredRepoManager struct {
	// Repos are known "preconfigured" repositories.
	Repos []Repo
	// Other is used to construct all other repositories.
	Other RepoManager
}

// Repo is a part of RepoManager interface.
func (rm *PreconfiguredRepoManager) Repo(ctx context.Context, repoKey RepoKey) (Repo, error) {
	for _, r := range rm.Repos {
		if r.RepoKey() == repoKey {
			return r, nil
		}
	}
	return rm.Other.Repo(ctx, repoKey)
}

// LocalDiskRepo implements Repo by fetching files from the local disk.
//
// It always expects to see "@pinned" as a revision in all calls. Attempting to
// compare "@pinned" to anything else is an error (see the PinnedVersion comment
// for details).
type LocalDiskRepo struct {
	// Root is an absolute native path to the repository checkout on disk.
	Root string
	// Key is the RepoKey this repository is known as.
	Key RepoKey
}

// RepoKey is a part of Repo interface.
func (r *LocalDiskRepo) RepoKey() RepoKey {
	return r.Key
}

// PickMostRecent is a part of Repo interface.
func (r *LocalDiskRepo) PickMostRecent(ctx context.Context, vers []string) (string, error) {
	var remote []string
	for _, ver := range vers {
		if ver != PinnedVersion {
			remote = append(remote, ver)
		}
	}
	if len(remote) == 0 {
		return PinnedVersion, nil
	}
	return "", errors.Reason("local disk repo was unexpectedly asked to compare remote revisions: %v", remote).Err()
}

// Prefetch is a part of Repo interface.
func (r *LocalDiskRepo) Prefetch(ctx context.Context, rev string, pathFilter func(p string) bool) error {
	if rev != PinnedVersion {
		return errors.Reason("local disk repo was unexpectedly asked to fetch a remote version %q", rev).Err()
	}
	return nil
}

// Fetch is a part of Repo interface.
func (r *LocalDiskRepo) Fetch(ctx context.Context, rev, path string) ([]byte, error) {
	if rev != PinnedVersion {
		return nil, errors.Reason("local disk repo was unexpectedly asked to fetch a remote version %q", rev).Err()
	}
	return os.ReadFile(filepath.Join(r.Root, filepath.FromSlash(path)))
}
