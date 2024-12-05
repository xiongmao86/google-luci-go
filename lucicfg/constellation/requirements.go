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
	"os"
	"path"
	"path/filepath"
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
	"go.starlark.net/syntax"

	"go.chromium.org/luci/starlark/interpreter"
)

const LucicfgRequirements = "lucicfg.requirements"

type Constellation struct {
	// Name is optional - if it's empty, it will be set when constellation is
	// loaded. Otherwise Requirements should ensure Name matches the name from
	// set_constellation_name.
	Name string

	Repo   string
	Ref    string
	Commit string
	Module string

	// RequirementsFile is the path to the lucicfg.requirements for the
	// constellation. It can be updated by Fetcher.
	RequirementsFile string

	// RequirementsContent contains the content of the lucicfg.requirements File.
	// It can be updated by Fetcher.
	// Note: if RequirementsContent is set without RequirementsFile, working
	// directory will be used as base path for the library.
	RequirementsContent any
}

func (c *Constellation) Base() string {
	return filepath.FromSlash(path.Dir(c.RequirementsFile))
}

type Requirements struct {
	Logger  func(file string, line int, message string)
	Fetcher Fetcher

	libs map[string]*Constellation
}

func (r *Requirements) Load(ctx context.Context, c *Constellation) (err error) {
	if r.libs == nil {
		r.libs = make(map[string]*Constellation)
	}

	m := &starlarkstruct.Module{
		Name:    "lucicfg",
		Members: make(starlark.StringDict),
	}

	var name starlark.String
	setFn := starlark.NewBuiltin("set_constellation_name", func(th *starlark.Thread, fn *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
		if name != "" {
			return nil, fmt.Errorf("set_constellation_name must called exactly once, got %s", name)
		}

		if err := starlark.UnpackArgs("set_constellation_name", args, kwargs, "name", &name); err != nil {
			return nil, err
		}

		name := name.GoString()
		if c.Name == "" {
			// Only entry constellation doesn't know the name before executing the
			// requirements.
			c.Name = name
			r.libs[name] = c
		}

		if c.Name != name {
			return nil, fmt.Errorf("constellation name mismatch: expected %q, got %s", c.Name, name)
		}
		if !strings.HasPrefix(name, "#") {
			return nil, fmt.Errorf("constellation name must start with #, got %s", name)
		}

		return starlark.None, nil
	})
	m.Members[setFn.Name()] = setFn

	reqFn := starlark.NewBuiltin("require", func(th *starlark.Thread, fn *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
		var (
			repo      starlark.String
			ref       starlark.String
			name      starlark.String
			commit    starlark.String
			gitmodule starlark.String
		)
		if err := starlark.UnpackArgs("require", args, kwargs,
			"repo", &repo,
			"ref", &ref,
			"expected_name", &name,
			"commit?", &commit,
			"gitmodule?", &gitmodule,
		); err != nil {
			return nil, err
		}

		dep := &Constellation{
			Name:   name.GoString(),
			Repo:   repo.GoString(),
			Ref:    ref.GoString(),
			Commit: commit.GoString(),
			Module: gitmodule.GoString(),
		}

		if cc, ok := r.libs[dep.Name]; ok {
			if cc.Repo != dep.Repo || cc.Commit != dep.Commit {
				return nil, fmt.Errorf("constellation conflicted %s: %s@%s with %s@%s", name, cc.Repo, cc.Commit, dep.Repo, dep.Commit)
			}
		}

		if err := r.Fetcher(ctx, c.Base(), dep); err != nil {
			return nil, fmt.Errorf("failed to fetch dependency: %s: %w", name, err)
		}
		r.libs[dep.Name] = dep

		// Load constellations recursively.
		return starlark.None, r.Load(ctx, dep)
	})
	m.Members[reqFn.Name()] = reqFn

	m.Freeze() // freeze lucicfg module

	th := &starlark.Thread{
		Name: c.RequirementsFile,
		Print: func(th *starlark.Thread, msg string) {
			position := th.CallFrame(1).Pos
			if r.Logger != nil {
				r.Logger(position.Filename(), int(position.Line), msg)
			} else {
				fmt.Fprintf(os.Stderr, "[%s:%d] %s\n", position.Filename(), position.Line, msg)
			}
		},
	}
	src := c.RequirementsContent
	if src == nil {
		if src, err = os.ReadFile(filepath.FromSlash(c.RequirementsFile)); err != nil {
			return fmt.Errorf("failed to read requirements file: %w", err)
		}
	}

	if _, err = starlark.ExecFileOptions(&syntax.FileOptions{}, th, c.RequirementsFile, src, starlark.StringDict{"lucicfg": m}); err != nil {
		return err
	}

	if name == "" {
		return fmt.Errorf("set_constellation_name must called exactly once")
	}

	return nil
}

func (r *Requirements) Packages() map[string]interpreter.Loader {
	loaders := make(map[string]interpreter.Loader)
	for name, c := range r.libs {
		loaders[name] = interpreter.FileSystemLoader(c.Base())
	}
	return loaders
}
