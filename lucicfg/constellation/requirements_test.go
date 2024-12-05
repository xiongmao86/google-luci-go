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
	"path/filepath"
	"testing"

	"go.starlark.net/starlark"

	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/starlark/interpreter"
)

func TestRequirementsLoad(t *testing.T) {
	ctx := context.Background()
	ftt.Run("ok", t, func(t *ftt.Test) {
		r := &Requirements{
			Fetcher: func(ctx context.Context, p string, c *Constellation) error {
				c.RequirementsFile = filepath.Join("testdata", c.Name[1:], LucicfgRequirements)
				return nil
			},
		}
		err := r.Load(ctx, &Constellation{
			RequirementsFile: filepath.Join("testdata", "a", LucicfgRequirements),
		})
		assert.ErrIsLike(t, err, nil)
		assert.Loosely(t, r.libs, should.Match(map[string]*Constellation{
			"#a": {Name: "#a", RequirementsFile: "testdata/a/lucicfg.requirements"},
			"#b": {
				Name: "#b",

				Repo:   "googlesource://host/path/to/repo/+/path/to/lucicfg/constellation",
				Ref:    "refs/heads/main",
				Commit: "<git commit>",

				RequirementsFile: "testdata/b/lucicfg.requirements",
			},
		}))

		ftt.Run("interpreter", t.T, func(t *ftt.Test) {
			intr := &interpreter.Interpreter{Packages: r.Packages()}
			intr.Packages[interpreter.MainPkg] = interpreter.FileSystemLoader(filepath.Join("testdata", "main"))

			err := intr.Init(ctx)
			assert.ErrIsLike(t, err, nil)
			d, err := intr.ExecModule(ctx, interpreter.MainPkg, "main.star")
			assert.ErrIsLike(t, err, nil)
			assert.Loosely(t, d, should.Match(starlark.StringDict{"x": starlark.String("42a"), "y": starlark.String("42b")}))
		})
	})

	ftt.Run("no name", t, func(t *ftt.Test) {
		r := &Requirements{
			Fetcher: func(ctx context.Context, p string, c *Constellation) error { return nil },
		}
		err := r.Load(ctx, &Constellation{RequirementsContent: ``})
		assert.ErrIsLike(t, err, "set_constellation_name must called exactly once")
	})
	ftt.Run("multiple name", t, func(t *ftt.Test) {
		r := &Requirements{
			Fetcher: func(ctx context.Context, p string, c *Constellation) error { return nil },
		}
		err := r.Load(ctx, &Constellation{RequirementsContent: `
lucicfg.set_constellation_name("#a")
lucicfg.set_constellation_name("#a")`})
		assert.ErrIsLike(t, err, "set_constellation_name must called exactly once")
	})
	ftt.Run("invalid name", t, func(t *ftt.Test) {
		r := &Requirements{
			Fetcher: func(ctx context.Context, p string, c *Constellation) error { return nil },
		}
		err := r.Load(ctx, &Constellation{RequirementsContent: `lucicfg.set_constellation_name("a")`})
		assert.ErrIsLike(t, err, "constellation name must start with #")
	})
	ftt.Run("name mismatch", t, func(t *ftt.Test) {
		r := &Requirements{
			Fetcher: func(ctx context.Context, p string, c *Constellation) error {
				if c.RequirementsContent == nil {
					c.RequirementsContent = `lucicfg.set_constellation_name("#c")`
				}
				return nil
			},
		}
		err := r.Load(ctx, &Constellation{RequirementsContent: `
lucicfg.set_constellation_name("#a")
lucicfg.require("repo", "ref", expected_name="#b")`})
		assert.ErrIsLike(t, err, "constellation name mismatch")
	})
	ftt.Run("conflicted", t, func(t *ftt.Test) {
		r := &Requirements{
			Fetcher: func(ctx context.Context, p string, c *Constellation) error {
				if c.RequirementsContent == nil {
					c.RequirementsContent = fmt.Sprintf(`lucicfg.set_constellation_name("%s")`, c.Name)
				}
				return nil
			},
		}
		err := r.Load(ctx, &Constellation{RequirementsContent: `
lucicfg.set_constellation_name("#a1")
lucicfg.require("repo", "ref", expected_name="#b", commit="abcd1")`})
		assert.ErrIsLike(t, err, nil)
		err = r.Load(ctx, &Constellation{RequirementsContent: `
lucicfg.set_constellation_name("#a2")
lucicfg.require("repo", "ref", expected_name="#b", commit="abcd2")`})
		assert.ErrIsLike(t, err, "constellation conflicted")
	})
}
