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
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"
	"unicode/utf8"

	"go.chromium.org/luci/common/api/gitiles"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
	gitilespb "go.chromium.org/luci/common/proto/gitiles"
	"go.chromium.org/luci/lucicfg/pkg/source"
)

type repoCache struct {
	// Already wired w/ correct auth to the correct host.
	client gitilespb.GitilesClient

	// e.g. infra/infra
	project string

	// path/to/<cache.repoRoot>/<sha256(remoteUrl)>
	repoRoot string
}

func (r *repoCache) Fetcher(ctx context.Context, ref, commit, pkgRoot string, prefetch func(kind source.ObjectKind, pkgRelPath string) bool) (source.Fetcher, error) {
	if prefetch == nil {
		return nil, errors.New("gitilessource.RepoCache.Fetcher: prefetch function is required (was nil)")
	}
	pkgRoot, err := source.NormalizePkgRoot(pkgRoot)
	if err != nil {
		return nil, err
	}

	// ensure `commit` in `ref`.
	// ensure `commit` is full hex.

	target := fmt.Sprintf("%s@%s", source.HashString(pkgRoot), commit)
	fullPath := filepath.Join(r.repoRoot, target)
	if _, err = os.Stat(fullPath); err != nil {
		// doesn't exist or some other error; wipe and repopulate
		os.RemoveAll(fullPath)

		rsp, err := r.client.Archive(ctx, &gitilespb.ArchiveRequest{
			Project: r.project,
			Ref:     commit,
			Format:  gitilespb.ArchiveRequest_GZIP,
			Path:    pkgRoot,
		})
		if err != nil {
			return nil, errors.Fmt(
				"gitilessource.RepoCache.Fetcher: fetching project=%q commit=%q path=%q: %w",
				r.project, commit, pkgRoot, err)
		}

		if err := extractTarball(rsp.Contents, r.repoRoot, target); err != nil {
			return nil, errors.Fmt(
				"gitilessource.RepoCache.Fetcher: extracting tarball project=%q commit=%q path=%q: %w",
				r.project, commit, pkgRoot, err)
		}
	} else {
		os.Chtimes(fullPath, time.Time{}, time.Now())
	}

	includedPaths := stringset.New(50)

	// do prefetch on unpacked data
	err = filepath.WalkDir(fullPath, func(path string, d fs.DirEntry, err error) error {
		if path == fullPath {
			return nil
		}
		relPath, err := filepath.Rel(fullPath, path)
		if err != nil {
			return err
		}
		var kind source.ObjectKind
		if d.IsDir() {
			kind = source.TreeKind
		} else if d.Type().IsRegular() || d.Type()&fs.ModeSymlink == 0 {
			kind = source.BlobKind
		} else if d.Type()&fs.ModeSymlink == 0 {
			kind = source.SymlinkKind
		}

		includeInFetcher := prefetch(kind, relPath)
		if kind == source.TreeKind {
			if !includeInFetcher {
				return fs.SkipDir
			}
		} else if includeInFetcher {
			includedPaths.Add(relPath)
		}

		return nil
	})
	if err != nil {
		return nil, errors.Fmt("gitilessource.RepoCache.Fetcher: walking %q: %w", fullPath, err)
	}

	return &fetcher{fullPath, includedPaths}, nil
}

func extractTarball(content []byte, repoRoot, subdirTarget string) error {
	tmpRoot, err := os.MkdirTemp(repoRoot, subdirTarget+"_")
	if err != nil {
		return errors.Fmt("creating tempdir in %q: %w", repoRoot, err)
	}
	finishedExtract := false
	defer func() {
		if !finishedExtract {
			os.RemoveAll(tmpRoot)
		}
	}()

	// Extract the entire thing.
	gzReader, err := gzip.NewReader(bytes.NewReader(content))
	if err != nil {
		return errors.Fmt("opening gzip Reader: %w", err)
	}
	for tarReader := tar.NewReader(gzReader); ; {
		// note; lucicfg has tarinsecurepath=0 set.
		hdr, err := tarReader.Next()
		if err == io.EOF {
			break // End of archive
		}
		if err != nil {
			return errors.Fmt("paging tarball: %w", err)
		}

		targetPath := filepath.Join(tmpRoot, hdr.Name)
		switch hdr.Typeflag {
		case tar.TypeReg:
			of, err := os.Create(targetPath)
			if err != nil {
				return errors.Fmt("creating file %q: %w", hdr.Name, err)
			}
			defer of.Close()

			if _, err := io.Copy(of, tarReader); err != nil {
				return errors.Fmt("writing file %q: %w", hdr.Name, err)
			}

		case tar.TypeDir:
			if err := os.MkdirAll(targetPath, 0755); err != nil {
				return errors.Fmt("creating directory %q: %w", hdr.Name, err)
			}

		case tar.TypeSymlink:
			oldNameB, err := io.ReadAll(tarReader)
			if err != nil {
				return errors.Fmt("extracting symlink %q: reading old name: %w", hdr.Name, err)
			}
			if !utf8.Valid(oldNameB) {
				return errors.Fmt("extracting symlink %q: target is invalid utf8: %x", hdr.Name, oldNameB)
			}
			oldName := string(oldNameB)
			if !filepath.IsLocal(oldName) {
				return errors.Fmt("extracting symlink %q: non-local target %q", hdr.Name, oldName)
			}

			if err := os.Symlink(oldName, targetPath); err != nil {
				return errors.Fmt("extracting symlink %q: %w", hdr.Name, err)
			}

		default:
			return errors.Fmt("unknown tarball entry type %q: %q", hdr.Typeflag, hdr.Name)
		}
	}

	if err := os.Chmod(tmpRoot, 0755); err != nil {
		return errors.Fmt("unable to chmod(%q, 0755): %w", tmpRoot, err)
	}

	newRoot := filepath.Join(repoRoot, subdirTarget)
	if err := os.Rename(tmpRoot, newRoot); err != nil {
		return errors.Fmt("unable to rename %q -> %q: %w", tmpRoot, newRoot, err)
	}

	finishedExtract = true
	return nil
}

func (r *repoCache) PickMostRecent(ctx context.Context, ref string, commits []string) (string, error) {
	commitSet := stringset.NewFromSlice(commits...)

	req := &gitilespb.LogRequest{
		Project:    r.project,
		Committish: ref,
	}

	for commit, err := range gitiles.IterLog(ctx, r.client, req, gitiles.NoLimit) {
		if err != nil {
			return "", err
		}
		if commitSet.Has(commit.Id) {
			return commit.Id, nil
		}
	}

	return "", errors.Fmt("unable to find any matching commits in %q@%q", r.project, ref)
}

func (r *repoCache) prune(perRepoMaxEntries int) {
	entries, err := os.ReadDir(r.repoRoot)
	if err != nil {
		log.Printf("gitilessource.repoCache.prune: ReadDir(%q): %s", r.repoRoot, err)
		return
	}
	if len(entries) <= perRepoMaxEntries {
		return
	}

	infos := make(map[fs.DirEntry]fs.FileInfo, len(entries))
	for _, entry := range entries {
		var err error
		infos[entry], err = entry.Info()
		if err != nil {
			log.Printf("gitilessource.repoCache.prune: entry(%v).Info(): %s", entry, err)
			continue
		}
	}

	// Reverse sort by time
	slices.SortFunc(entries, func(a, b fs.DirEntry) int {
		return infos[b].ModTime().Compare(infos[a].ModTime())
	})

	// prune everything past perRepoMaxEntries
	for _, entry := range entries[perRepoMaxEntries:] {
		os.RemoveAll(filepath.Join(r.repoRoot, entry.Name()))
	}
}

func newRepoCache(client gitilespb.GitilesClient, project string, repoRoot string) (*repoCache, error) {
	if err := os.MkdirAll(repoRoot, 0777); err != nil {
		return nil, fmt.Errorf("making root dir: %w", err)
	}
	return &repoCache{client, project, repoRoot}, nil
}
