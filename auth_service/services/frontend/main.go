// Copyright 2021 The LUCI Authors.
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

// Package main is the main point of entry for the CrIA frontend.
package main

import (
	"context"
	"net/http"

	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/gaeemulation"
	"go.chromium.org/luci/server/module"
	"go.chromium.org/luci/server/router"
	"go.chromium.org/luci/server/templates"
)

const templatePath = "templates"

// handleIndex serves homepage of CrIA.
func handleIndex(ctx *router.Context) {
	templates.MustRender(
		ctx.Context, ctx.Writer, "pages/index.html", nil)
}

// changeLogHandler serves the change log page of CrIA.
func changeLogHandler(ctx *router.Context) {
	templates.MustRender(
		ctx.Context, ctx.Writer, "pages/change_log.html", templates.Args{})
}

func main() {

	modules := []module.Module{
		gaeemulation.NewModuleFromFlags(),
	}

	server.Main(nil, modules, func(srv *server.Server) error {
		if !srv.Options.Prod {
			srv.Routes.Static("/static", nil, http.Dir("./static"))
		}

		templatesBundle := &templates.Bundle{
			Loader: templates.FileSystemLoader("templates"),
			DebugMode: func(context.Context) bool {
				return !srv.Options.Prod
			},
			DefaultTemplate: "base",
		}

		htmlPageMW := router.NewMiddlewareChain(
			templates.WithTemplates(templatesBundle),
		)
		srv.Routes.GET("/", htmlPageMW, handleIndex)
		srv.Routes.GET("/change_log", htmlPageMW, changeLogHandler)
		return nil
	})
}
