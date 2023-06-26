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
	"fmt"
	"net/http"
	"regexp"

	"go.chromium.org/luci/server/router"
	"go.chromium.org/luci/server/templates"
)

var analysisPageRE = regexp.MustCompile("^/analysis/b/([0-9]+)$")

// IndexPage serves a GET request for the index page for the frontend
func IndexPage(ctx *router.Context) {
	templates.MustRender(ctx.Request.Context(), ctx.Writer, "pages/index.html", templates.Args{})
}

func Redirect(redirectURL string) func(ctx *router.Context) {
	return func(ctx *router.Context) {
		if matches := analysisPageRE.FindStringSubmatch(ctx.Request.URL.Path); len(matches) > 0 {
			http.Redirect(ctx.Writer, ctx.Request, fmt.Sprintf("%s/analysis/b/%s", redirectURL, matches[1]), http.StatusFound)
		}
		http.Redirect(ctx.Writer, ctx.Request, redirectURL, http.StatusFound)
	}
}
