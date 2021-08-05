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

package main

import (
	"encoding/json"
	"fmt"
	"strconv"

	"go.chromium.org/luci/auth_service/impl"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/gaeemulation"
	"go.chromium.org/luci/server/module"
	"go.chromium.org/luci/server/router"
)

// handler for snapshot
func snapshotHandler(ctx *router.Context) {
	// TODO(cjacomet): remove handler and replace with internal
	// replication handler
	id, err := strconv.Atoi(ctx.Params.ByName("ID"))
	if err != nil {
		logging.Infof(ctx.Context, "err: %v", err)
		return
	}
	snap, err := impl.GetAuthDBSnapshot(ctx, id)
	if err != nil {
		logging.Infof(ctx.Context, "err: %v", err)
		return
	}
	res, err := json.MarshalIndent(snap, "", " ")
	if err != nil {
		logging.Infof(ctx.Context, "err: %v", err)
		return
	}
	fmt.Fprintf(ctx.Writer, "%s", res)
}

func main() {
	modules := []module.Module{
		gaeemulation.NewModuleFromFlags(),
	}

	server.Main(nil, modules, func(srv *server.Server) error {
		srv.Routes.GET("/", router.MiddlewareChain{}, func(ctx *router.Context) {
			logging.Infof(ctx.Context, "Hello")
			fmt.Fprintf(ctx.Writer, "Hello from backend %s", ctx.Request.URL.Path)
		})

		srv.Routes.GET("/snapshot/:ID", router.MiddlewareChain{}, snapshotHandler)
		return nil
	})
}
