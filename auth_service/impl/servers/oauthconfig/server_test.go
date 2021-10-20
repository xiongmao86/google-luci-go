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

package oauthconfig

import (
	"context"
	"testing"

	"go.chromium.org/luci/auth_service/api/rpcpb"
	"go.chromium.org/luci/auth_service/impl/model"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	"google.golang.org/protobuf/types/known/emptypb"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
	_ "go.chromium.org/luci/gae/service/datastore/crbug1242998safeget"
)

func TestOAuthServer(t *testing.T) {
	t.Parallel()
	srv := Server{}

	Convey("GetOAuthConfig RPC call", t, func() {
		ctx := memory.Use(context.Background())

		So(datastore.Put(ctx,
			&model.AuthGlobalConfig{
				OAuthAdditionalClientIDs: []string{
					"add-client-id-1",
					"add-client-id-2",
					"add-client-id-3",
				},
				OAuthClientID:     "test.client.id",
				OAuthClientSecret: "test.client.secret",
				TokenServerURL:    "test.token.server.url",
				SecurityConfig:    []byte("test.security.config"),
			}), ShouldBeNil)

		responseConfig := &rpcpb.OAuthConfig{
			AdditionalClientIds: []string{
				"add-client-id-1",
				"add-client-id-2",
				"add-client-id-3",
			},
			ClientId:       "test.client.id",
			ClientSecret:   "test.client.secret",
			TokenServerUrl: "test.token.server.url",
			SecurityConfig: "test.security.config",
		}

		resp, err := srv.GetOAuthConfig(ctx, &emptypb.Empty{})
		So(err, ShouldBeNil)
		So(responseConfig, ShouldResembleProto, resp)

	})
}
