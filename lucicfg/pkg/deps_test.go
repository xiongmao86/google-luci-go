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
	"testing"

	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/starlark/interpreter"
)

func TestDiscoverDeps(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	t.Run("Local only: OK", func(t *testing.T) {
		repos, local := prepRepos(t,
			map[string]string{
				"main/PACKAGE.star": `Not actually loaded, was already loaded`,
				"local/PACKAGE.star": `
					pkg.declare(
						name = "@local-1",
						lucicfg = "1.2.4",
					)
					pkg.depend(
						name = "@local-2",
						source = pkg.source.local(
							path = "deeper",
						)
					)
					pkg.depend(
						name = "@local-3",
						source = pkg.source.local(
							path = "../outside",
						)
					)
					pkg.resources(["**/*.cfg"])
				`,
				"local/file.star":  `Works`,
				"local/file.cfg":   `Also works`,
				"local/hidden.bin": `Doesn't work`,
				"local/deeper/PACKAGE.star": `
					pkg.declare(
						name = "@local-2",
						lucicfg = "1.2.5",
					)
					pkg.depend(
						name = "@local-1",  # cycles are fine
						source = pkg.source.local(
							path = "..",
						)
					)
					pkg.depend(
						name = "@local-3",  # "diamond" deps are fine
						source = pkg.source.local(
							path = "../../outside",
						)
					)
				`,
				"local/deeper/file.star": `Works`,
				"outside/PACKAGE.star": `
					pkg.declare(
						name = "@local-3",
						lucicfg = "1.2.6",
					)
				`,
			},
			nil,
		)

		deps, err := discoverDeps(ctx, &DepContext{
			Package:     "@main",
			Version:     PinnedVersion,
			Repo:        local,
			Path:        "main",
			RepoManager: repos,
			Known: &Definition{
				Name:              "@main",
				MinLucicfgVersion: [3]int{1, 2, 3},
				Deps: []*DepDecl{
					{
						Name:      "@local-1",
						LocalPath: "../local",
					},
				},
			},
		})

		assert.NoErr(t, err)
		assert.That(t, deps, should.Match([]*Dep{
			{
				Package: "@local-1",
				Min:     [3]int{1, 2, 4},
				Code:    deps[0].Code,
			},
			{
				Package: "@local-2",
				Min:     [3]int{1, 2, 5},
				Code:    deps[1].Code,
			},
			{
				Package: "@local-3",
				Min:     [3]int{1, 2, 6},
				Code:    deps[2].Code,
			},
		}))

		// Verify can read Starlark files and resources.
		local1 := deps[0].Code
		_, src, err := local1(ctx, "file.star")
		assert.NoErr(t, err)
		assert.That(t, src, should.Equal("Works"))
		_, src, err = local1(ctx, "file.cfg")
		assert.NoErr(t, err)
		assert.That(t, src, should.Equal("Also works"))

		// Can't read undeclared resource.
		_, _, err = local1(ctx, "hidden.bin")
		assert.That(t, err, should.ErrLike(
			`this non-starlark file is not declared as a resource in pkg.resources(...) in PACKAGE.star of "@local-1" and cannot be loaded`))

		// Can't read missing files.
		_, _, err = local1(ctx, "unknown.star")
		assert.That(t, err, should.Equal(interpreter.ErrNoModule))

		// CAN directly read files from the nested packages. Strictly speaking this
		// is wrong, but preventing it may be non-trivial, so we allow it for now.
		_, src, err = local1(ctx, "deeper/file.star")
		assert.NoErr(t, err)
		assert.That(t, src, should.Equal("Works"))
	})
}

func prepRepos(t *testing.T, local map[string]string, remote map[string]string) (RepoManager, *LocalDiskRepo) {
	localRepo := &LocalDiskRepo{
		Root: prepDisk(t, local),
		Key:  RepoKey{Root: true},
	}
	return &PreconfiguredRepoManager{
		Repos: []Repo{localRepo},
		Other: &TestRepoManager{
			Root: prepDisk(t, remote),
		},
	}, localRepo
}

// Success.
//	Picks correct versions.
//	Discards no longer referenced packages.
//	Prefetches resources.
//	Loader works correctly.

// Broken PACKAGE.star
// Unexpected name in PACKAGE.star
// Local dependency outside of repo
// Local + remote dep at the same time.
// Two different remote deps at the same time.

// Inject errors into:
//	Fetch
//	Prefetch
//	PickMostRecent
