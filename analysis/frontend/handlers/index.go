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

package handlers

import (
	"log"

	"go.chromium.org/luci/analysis/internal/bugs/buganizer"
	"go.chromium.org/luci/server/router"
	"go.chromium.org/luci/server/templates"
	"google.golang.org/appengine"
)

// IndexPage serves a GET request for the index page.
func (h *Handlers) IndexPage(ctx *router.Context) {

	connected, err := buganizer.TestBuganizerConnection(appengine.NewContext(ctx.Request))

	if err != nil {
		log.Fatalf("Failed to call echo service %v", err)
	}

	if connected {
		log.Default().Printf("Connected to buganizer")
	}

	templates.MustRender(ctx.Context, ctx.Writer, "pages/index.html", templates.Args{})
}
