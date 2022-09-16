// Copyright 2019 The LUCI Authors.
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

package internal

import (
	"go.chromium.org/luci/config/server/cfgmodule"
	"go.chromium.org/luci/resultdb/internal/rpcquota"
	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/gerritauth"
	"go.chromium.org/luci/server/limiter"
	"go.chromium.org/luci/server/module"
	quota "go.chromium.org/luci/server/quotabeta"
	"go.chromium.org/luci/server/redisconn"
	"go.chromium.org/luci/server/secrets"
	"go.chromium.org/luci/server/span"
	"go.chromium.org/luci/server/tq"
)

// Main registers all dependencies and runs a service.
func Main(init func(srv *server.Server) error) {
	modules := []module.Module{
		cfgmodule.NewModuleFromFlags(),
		rpcquota.NewModuleFromFlags(),
		gerritauth.NewModuleFromFlags(),
		limiter.NewModuleFromFlags(),
		redisconn.NewModuleFromFlags(),
		// TODO: cfgmodule.NewModuleFromFlags(),  ?  quota and/or quotaconfig need this.
		quota.NewModuleFromFlags(),
		secrets.NewModuleFromFlags(),
		span.NewModuleFromFlags(),
		tq.NewModuleFromFlags(),
		// TODO: only resultdb & recorder need rpcquota.
	}
	server.Main(nil, modules, func(srv *server.Server) error {
		srv.PRPC.Authenticator = &auth.Authenticator{
			Methods: []auth.Method{
				// The default method used by majority of clients.
				&auth.GoogleOAuth2Method{
					Scopes: []string{"https://www.googleapis.com/auth/userinfo.email"},
				},
				// For authenticating calls from Gerrit plugins.
				&gerritauth.Method,
			},
		}
		return init(srv)
	})
}
