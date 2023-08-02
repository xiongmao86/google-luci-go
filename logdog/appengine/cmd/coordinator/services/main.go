// Copyright 2015 The LUCI Authors.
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
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server"

	registrationPb "go.chromium.org/luci/logdog/api/endpoints/coordinator/registration/v1"
	servicesPb "go.chromium.org/luci/logdog/api/endpoints/coordinator/services/v1"
	"go.chromium.org/luci/logdog/appengine/coordinator/endpoints/registration"
	"go.chromium.org/luci/logdog/appengine/coordinator/endpoints/services"
	"go.chromium.org/luci/logdog/server/config"
	"go.chromium.org/luci/server/gaeemulation"
	"go.chromium.org/luci/server/module"
)

// Run installs and executes this site.
func main() {
	modules := []module.Module{
		gaeemulation.NewModuleFromFlags(), // For datastore support.
	}

	server.Main(nil, modules, func(srv *server.Server) error {
		// Install the in-memory cache for configs in datastore, warm it up.
		srv.Context = config.WithStore(srv.Context, &config.Store{})
		if _, err := config.Config(srv.Context); err != nil {
			return errors.Annotate(err, "failed to fetch the initial service config").Err()
		}

		// Register pRPC services.
		servicesPb.RegisterServicesServer(srv, services.New(services.ServerSettings{
			NumQueues: 10,
		}))
		registrationPb.RegisterRegistrationServer(srv, registration.New())
		return nil
	})

	// r := router.New()

	// // Setup Cloud Endpoints.
	// svr := prpc.Server{
	// 	UnaryServerInterceptor: grpcutil.ChainUnaryServerInterceptors(
	// 		grpcmon.UnaryServerInterceptor,
	// 		auth.AuthenticatingInterceptor([]auth.Method{
	// 			&gaeserver.OAuth2Method{Scopes: []string{gaeserver.EmailScope}},
	// 		}).Unary(),
	// 	),
	// }
	// servicesPb.RegisterServicesServer(&svr, services.New(services.ServerSettings{
	// 	NumQueues: 10,
	// }))
	// registrationPb.RegisterRegistrationServer(&svr, registration.New())

	// // Standard HTTP endpoints.
	// base := standard.Base().Extend(config.Middleware(&config.Store{}))
	// svr.InstallHandlers(r, base)
	// standard.InstallHandlers(r)

	// http.Handle("/", r)
	// appengine.Main()
}
