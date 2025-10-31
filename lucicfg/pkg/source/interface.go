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

// Package source contains interfaces which cover lucicfg package data sources.
//
// Implementations include:
//   - ../gitsource
//   - ../gitilessource
package source

import "context"

// Cache is a root object which allows management of multiple RepoCaches.
type Cache interface {
	// ForRepo returns a repo-specific cache object which allows you to create new
	// Fetchers which implement [Fetcher].
	//
	// The state for the RepoCache will be a subdirectory of the Cache's cacheRoot,
	// using Base64URLSafeRaw(SHA256(url)) as the subdirectory name. The
	// responsibility of normalizing repo URLs falls on the caller (e.g. if
	// `.../blah` and `.../blah.git` actually are the same repo, this function will
	// return two separate caches for them).
	//
	// Calling ForRepo multiple times with the same `url` will return an identical
	// RepoCache.
	ForRepo(ctx context.Context, url string) (RepoCache, error)

	// Releases any process resources associated with this Cache.
	Shutdown()
}

// RepoCache caches interactions with a single remote repo.
type RepoCache interface {
	Fetcher(ctx context.Context, ref, commit, pkgRoot string, prefetch func(kind ObjectKind, pkgRelPath string) bool) (Fetcher, error)

	Order(ctx context.Context, ref string, commits []string) ([]string, error)
}

type Fetcher interface {
	Read(ctx context.Context, pkgRelPath string) ([]byte, error)
}
