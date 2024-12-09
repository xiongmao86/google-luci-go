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
	f "flag"
	"fmt"
	"net/http"
	"strings"

	"go.chromium.org/luci/server/router"
)

// RegisterRoutes registers routes explicitly handled by the handler.
func RegisterRoutes(r *router.Router, mw router.MiddlewareChain) {
	uiRedirectURL := "luci-milo-dev.appspot.com/ui/tests"
	f.StringVar(
		&uiRedirectURL,
		"ui-redirect-url",
		uiRedirectURL,
		"The LUCI UI URL to redirect requests for the UI to.",
	)

	r.GET("/", nil, func(ctx *router.Context) {
		url := fmt.Sprintf("https://%s%s", uiRedirectURL, ctx.Request.URL.Path)
		url = strings.TrimSuffix(url, "tests/")
		http.Redirect(ctx.Writer, ctx.Request, url, http.StatusFound)
	})

	r.NotFound(nil, func(ctx *router.Context) {
		url := fmt.Sprintf("https://%s%s", uiRedirectURL, ctx.Request.URL.Path)
		http.Redirect(ctx.Writer, ctx.Request, url, http.StatusFound)
	})
}
