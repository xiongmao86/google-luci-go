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

package main

import (
	"fmt"
	"net/http"

	"go.chromium.org/luci/common/logging"
	luciserver "go.chromium.org/luci/server"
	"go.chromium.org/luci/server/router"

	"go.chromium.org/luci/analysis/internal/ants/testresults/exporter"
	"go.chromium.org/luci/analysis/server"

	_ "go.chromium.org/luci/server/encryptedcookies/session/datastore"
)

// main implements the entrypoint for the api service.
// This is the only service accessible from analysis.api.luci.app.
func main() {
	server.Main(func(srv *luciserver.Server) error {
		if err := server.RegisterPRPCHandlers(srv); err != nil {
			return err
		}
		server.RegisterPubSubHandlers()
		server.RegisterCrons(srv)

		// Redirect the frontend to RPC explorer.
		srv.Routes.GET("/", nil, func(ctx *router.Context) {
			http.Redirect(ctx.Writer, ctx.Request, "/rpcexplorer/", http.StatusFound)
		})

		srv.Routes.GET("/internal/admin/ensure-ants-schema", router.MiddlewareChain{}, func(ctx *router.Context) {
			reqCtx := ctx.Request.Context()

			client, err := exporter.NewClient(reqCtx, "luci-analysis-dev")
			if err != nil {
				errStatus := http.StatusInternalServerError
				logging.Errorf(reqCtx, "Failed to create AnTS exporter client: %v", err)
				http.Error(ctx.Writer, fmt.Sprintf("Failed to create AnTS exporter client: %s", err), errStatus)
				return
			}
			defer client.Close()

			if err := client.TestSchema(reqCtx); err != nil {
				logging.Errorf(reqCtx, "Failed to ensure AnTS schema: %v", err)
				http.Error(ctx.Writer, fmt.Sprintf("Failed to ensure AnTS schema: %s", err), http.StatusInternalServerError)
				return
			}
			ctx.Writer.Header().Set("Content-Type", "text/plain")
			fmt.Fprintf(ctx.Writer, "AnTS test results schema ensured successfully for project %s.", "luci-analysis-dev")
		})
		return nil
	})
}
