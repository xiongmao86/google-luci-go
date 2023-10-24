// Copyright 2023 The LUCI Authors.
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
	"context"
	"fmt"
	"io"

	"go.chromium.org/luci/auth/identity"
	bbpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/grpc/prpc"
	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/openid"
	"go.chromium.org/luci/server/cron"
	"go.chromium.org/luci/server/encryptedcookies"
	"go.chromium.org/luci/server/gaeemulation"
	"go.chromium.org/luci/server/gerritauth"
	"go.chromium.org/luci/server/loginsessions"
	"go.chromium.org/luci/server/module"
	"go.chromium.org/luci/server/router"
	"go.chromium.org/luci/server/secrets"

	"go.chromium.org/luci/cloudbuild/rpc"
	"go.chromium.org/luci/cloudbuild/tasks"

	// Use datastore as a backend for auth session and TQ transactions.
	_ "go.chromium.org/luci/server/encryptedcookies/session/datastore"
	_ "go.chromium.org/luci/server/tq/txn/datastore"
)

func handlePubSubMessage(ctx *router.Context, identity identity.Identity, handler func(context.Context, io.Reader) error) {
	if got := auth.CurrentIdentity(ctx.Request.Context()); got != identity {
		logging.Errorf(ctx.Request.Context(), "Expecting ID token of %q, got %q", identity, got)
		ctx.Writer.WriteHeader(403)
	} else {
		switch err := handler(ctx.Request.Context(), ctx.Request.Body); {
		case err == nil:
			ctx.Writer.WriteHeader(200)
		case transient.Tag.In(err):
			logging.Warningf(ctx.Request.Context(), "Encounter transient error when processing pubsub msg: %s", err)
			ctx.Writer.WriteHeader(500) // PubSub will resend this msg.
		default:
			logging.Errorf(ctx.Request.Context(), "Encounter non-transient error when processing pubsub msg: %s", err)
			ctx.Writer.WriteHeader(202)
		}
	}
}

func main() {
	// Additional modules that extend the server functionality.
	modules := []module.Module{
		cron.NewModuleFromFlags(),
		encryptedcookies.NewModuleFromFlags(),
		gaeemulation.NewModuleFromFlags(),
		loginsessions.NewModuleFromFlags(),
		secrets.NewModuleFromFlags(),
	}

	server.Main(nil, modules, func(srv *server.Server) error {
		srv.SetRPCAuthMethods([]auth.Method{
			// The default method used by majority of clients.
			&auth.GoogleOAuth2Method{
				Scopes: []string{"https://www.googleapis.com/auth/userinfo.email"},
			},
		})
		srv.ConfigurePRPC(func(p *prpc.Server) {
			// Allow cross-origin calls, in particular calls using Gerrit auth
			// headers.
			p.AccessControl = func(context.Context, string) prpc.AccessControlDecision {
				return prpc.AccessControlDecision{
					AllowCrossOriginRequests: true,
					AllowCredentials:         true,
					AllowHeaders:             []string{gerritauth.Method.Header},
				}
			}
			// TODO(crbug/1082369): Remove this workaround once field masks can be
			// decoded.
			p.HackFixFieldMasksForJSON = true
		})

		// Register the task backend service
		bbpb.RegisterTaskBackendServer(srv, &rpc.TaskBackend{})

		// PubSub push handler processing messages
		oidcMW := router.NewMiddlewareChain(
			auth.Authenticate(&openid.GoogleIDTokenAuthMethod{
				AudienceCheck: openid.AudienceMatchesHost,
			}),
		)
		// swarming-go-pubsub@ is a part of the PubSub Push subscription config.
		swarmingPusherID := identity.Identity(fmt.Sprintf("user:cloud-build-backend-go-pubsub@%s.iam.gserviceaccount.com", srv.Options.CloudProject))
		srv.Routes.POST("/push-handlers/cloud-build-backend-go/notify", oidcMW, func(ctx *router.Context) {
			handlePubSubMessage(ctx, swarmingPusherID, tasks.HandleBuildNotificaiton)
		})

		return nil
	})
}
