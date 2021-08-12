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

package userhtml

import (
	"context"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/dustin/go-humanize"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/xsrf"
	"go.chromium.org/luci/server/router"
	"go.chromium.org/luci/server/templates"
)

type startTimeContextKey int

// InstallHandlers adds HTTP handlers that render HTML pages.
func InstallHandlers(srv *server.Server) {
	m := router.NewMiddlewareChain(
		func(c *router.Context, next router.Handler) {
			c.Context = context.WithValue(c.Context, startTimeContextKey(0), clock.Now(c.Context))
			next(c)
		},
		templates.WithTemplates(prepareTemplates(&srv.Options, "../internal/userhtml/templates")),
		auth.Authenticate(srv.CookieAuth),
	)

	srv.Routes.GET("/recents", m, recentsPage)
	srv.Routes.GET("/recents/:Project", m, recentsPage)
	srv.Routes.GET("/runDetails/:Project/:Run", m, runDetails)
}

// prepareTemplates configures templates.Bundle used by all UI handlers.
//
// In particular it includes a set of default arguments passed to all templates.
func prepareTemplates(opts *server.Options, templatesPath string) *templates.Bundle {
	versionID := "unknown"
	if idx := strings.LastIndex(opts.ContainerImageID, ":"); idx != -1 {
		versionID = opts.ContainerImageID[idx+1:]
	}
	return &templates.Bundle{
		Loader:          templates.FileSystemLoader(templatesPath),
		DebugMode:       func(context.Context) bool { return !opts.Prod },
		DefaultTemplate: "base",
		FuncMap: template.FuncMap{
			"RelTime": func(now, ts time.Time) string {
				return humanize.RelTime(ts, now, "ago", "from now")
			},
			"FmTime": func(ts time.Time) string {
				return ts.Format("Mon Jan 2 15:04:05.000 MST 2006")
			},
			// Pair combines two args into one map with keys "First" and "Second", to
			// pass pairs to templates (that in golang can accept only one argument).
			"Pair": func(a1, a2 interface{}) map[string]interface{} {
				return map[string]interface{}{
					"First":  a1,
					"Second": a2,
				}
			},
			"ByStatus": func(tjs []*run.Tryjob) map[string][]*run.Tryjob {
				ret := map[string][]*run.Tryjob{}
				for _, t := range tjs {
					k := strings.Title(strings.ToLower(t.Status.String()))
					l, ok := ret[k]
					if !ok {
						l = make([]*run.Tryjob, 0)
					}
					ret[k] = append(l, t)
				}
				return ret
			},
			"UITryjob": func(t *run.Tryjob) *uiTryjob {
				return &uiTryjob{
					Link:    tryjobLink(t),
					Class:   toCSSClass(t),
					Display: t.Definition.GetBuildbucket().Builder.Builder,
				}
			},
			"Split": func(s string) []string {
				return strings.Split(s, "\n")
			},
			"LogTypeString": func(rle *run.LogEntry) string {
				if rle.GetTryjobsRequirementUpdated() != nil {
					return "Tryjob Requirements Updated"
				}
				if rle.GetConfigChanged() != nil {
					return "Config Changed"
				}
				if rle.GetStarted() != nil {
					return "Started"
				}
				if rle.GetCreated() != nil {
					return "Created"
				}
				panic("Unknown kind of LogEntry")
			},
		},
		DefaultArgs: func(ctx context.Context, e *templates.Extra) (templates.Args, error) {
			loginURL, err := auth.LoginURL(ctx, e.Request.URL.RequestURI())
			if err != nil {
				return nil, err
			}
			logoutURL, err := auth.LogoutURL(ctx, e.Request.URL.RequestURI())
			if err != nil {
				return nil, err
			}
			token, err := xsrf.Token(ctx)
			if err != nil {
				return nil, err
			}
			return templates.Args{
				"AppVersion":  versionID,
				"IsAnonymous": auth.CurrentIdentity(ctx) == identity.AnonymousIdentity,
				"User":        auth.CurrentUser(ctx),
				"LoginURL":    loginURL,
				"LogoutURL":   logoutURL,
				"XsrfToken":   token,
				"Now":         startTime(ctx),
				"HandlerDuration": func() time.Duration {
					return clock.Now(ctx).Sub(startTime(ctx))
				},
			}, nil
		},
	}
}

func tryjobLink(r *run.Tryjob) string {
	parts := strings.SplitN(r.ExternalId, "/", 3)
	backend, host, location := parts[0], parts[1], parts[2]
	if backend != "buildbucket" {
		panic("Only buildbucket tryjobs are supported.")
	}
	return fmt.Sprintf("https://%s/build/%s", host, location)
}

func startTime(c context.Context) time.Time {
	ts, ok := c.Value(startTimeContextKey(0)).(time.Time)
	if !ok {
		panic("impossible, startTimeContextKey is not set")
	}
	return ts
}
