// Copyright 2022 The LUCI Authors.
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

package cq

import (
	"context"

	cq "go.chromium.org/luci/cv/api/recipe/v1"
	"go.chromium.org/luci/luciexe/build"
)

var reader func(context.Context) *cq.Input

func init() {
	// TODO(mknyszek): This should probably have it's own namespace rather than
	// taking $recipe_engine/cq, but we'd need to plumb in that information.
	build.MakePropertyReader("$recipe_engine/cq", &reader)
}

// Input returns CV-set input properties.
func Input(ctx context.Context) *cq.Input {
	return reader(ctx)
}
