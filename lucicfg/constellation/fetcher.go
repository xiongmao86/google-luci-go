// Copyright 2024 The LUCI Authors.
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

package constellation

import (
	"context"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"strings"

	"go.chromium.org/luci/common/exec"
)

type Fetcher func(ctx context.Context, base string, c *Constellation) error

var (
	_ Fetcher = GeneralFetcher
	_ Fetcher = TBIFetcher
)

// GeneralFetcher provides the default way to fetch constellations. It relies
// on host network to make sources available.
func GeneralFetcher(ctx context.Context, base string, c *Constellation) error {
	u, err := url.Parse(c.Repo)
	if err != nil {
		return err
	}
	u.Path += "/" // Ensure path ends with "/"
	base = filepath.Clean(base)

	var depSubdir string
	if idx := strings.Index(u.Path, "/+/"); idx == -1 {
		return fmt.Errorf("invalid repository; must be schema://host/path/to/repo/+/path/to/lucicfg/constellation")
	} else {
		depSubdir = filepath.Clean(filepath.FromSlash(u.Path[idx+2:]))
	}

	if c.Module != "" {
		root, err := git(ctx, "-C", base, "rev-parse", "--show-toplevel")
		if err != nil {
			return fmt.Errorf("failed to get git root: %w", err)
		}

		ls, err := git(ctx, "-C", root, "ls-tree", "--full-name", "HEAD", ":"+c.Module)
		if err != nil {
			return err
		}
		var m fs.FileMode
		if _, err := fmt.Sscanf(ls, "%d commit %s", &m, &c.Commit); err != nil {
			return fmt.Errorf("failed to parse ls-tree: %w: %q", err, ls)
		}
		if c.Commit == "" {
			return fmt.Errorf("commit not found from %q", ls)
		}

		// Try reuse git submodule if it's clean.
		modBase := filepath.Join(root, c.Module)
		if st, err := git(ctx, "-C", modBase, "status", "--porcelain"); err != nil {
			return fmt.Errorf("failed to check git status: %w", err)
		} else if st == "" {
			c.RequirementsFile = filepath.Join(modBase, depSubdir, LucicfgRequirements)
			return nil
		}
	}

	switch u.Scheme {
	case "googlesource":
		panic("not implemented")
	default:
		return fmt.Errorf("unknown repo scheme: %s", u)
	}
}

func git(ctx context.Context, args ...string) (string, error) {
	cmd := exec.Command(ctx, "git", args...)
	b, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w\n%s", err, string(b))
	}
	return strings.TrimSpace(string(b)), nil
}

func TBIFetcher(ctx context.Context, parentPath string, c *Constellation) error {
	panic("not implemented")
}
