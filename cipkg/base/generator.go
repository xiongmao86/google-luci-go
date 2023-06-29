// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package base

import (
	"context"
	"fmt"
	"os"
	"strings"

	"go.chromium.org/luci/cipkg/base/generators"
	"go.chromium.org/luci/cipkg/core"
	"go.chromium.org/luci/common/system/environ"
)

// Generator is the general purpose generator which generates dependencies and
// computes cross-compile tuples recursively.
type Generator struct {
	Metadata     *core.Action_Metadata
	Args         []string
	Env          environ.Env
	Dependencies []generators.Dependency
}

func (g *Generator) Generate(ctx context.Context, plats generators.Platforms) (*core.Action, error) {
	var deps []*core.Action_Dependency
	envDeps := make(map[string][]string)
	for _, d := range g.Dependencies {
		a, err := d.Generate(ctx, plats)
		if err != nil {
			return nil, err
		}
		deps = append(deps, &core.Action_Dependency{
			Action:  a,
			Runtime: d.Runtime,
		})
		envDeps[d.Type.String()] = append(envDeps[d.Type.String()], fmt.Sprintf("{{.%s}}", a.Metadata.Name))
	}

	env := g.Env.Clone()

	// Add dependencies' environment variables. Iterate through dependency types
	// to ensure a deterministic order.
	for i := generators.DepsUnknown; i < generators.DepsMaxNum; i++ {
		if deps, ok := envDeps[i.String()]; ok {
			env.Set(i.String(), strings.Join(deps, string(os.PathListSeparator)))
		}
	}

	return &core.Action{
		Metadata: g.Metadata,
		Deps:     deps,
		Spec: &core.Action_Command{
			Command: &core.ActionCommand{
				Args: g.Args,
				Env:  env.Sorted(),
			},
		},
	}, nil
}
