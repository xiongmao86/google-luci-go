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
	"encoding/base64"
	"flag"
	"net/http"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/flag/stringlistflag"
	"go.chromium.org/luci/common/proto/sidecar"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/grpc/grpcutil"
	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authdb"
	"go.chromium.org/luci/server/auth/openid"
)

func main() {
	var openIDAudience stringlistflag.Flag

	flag.Var(
		&openIDAudience,
		"sidecar-open-id-rpc-auth-audience",
		"Additional accepted value of `aud` claim in OpenID tokens, can be repeated",
	)

	server.Main(nil, nil, func(srv *server.Server) error {
		sidecar.RegisterAuthServer(srv, &authServerImpl{
			// Details about the server returned to clients.
			info: &sidecar.ServerInfo{
				SidecarService: srv.Options.TsMonServiceName,
				SidecarJob:     srv.Options.TsMonJobName,
				SidecarHost:    srv.Options.Hostname,
				SidecarVersion: srv.Options.ImageVersion(),
			},
			// Authentication methods used by Authenticate RPC to authenticate
			// end-user requests. Note that there's a separate stack of auth methods
			// used to authenticate RPCs to the sidecar server itself. It is
			// configured by server.Server as usual.
			authenticator: auth.Authenticator{
				Methods: []auth.Method{
					// Preferred method using OpenID identity tokens (JWTs).
					&openid.GoogleIDTokenAuthMethod{
						AudienceCheck: openid.AudienceMatchesHost,
						Audience:      openIDAudience,
						SkipNonJWT:    true, // pass OAuth2 access tokens through
					},
					// Fallback method to support Google OAuth2 access tokens. Slow.
					&auth.GoogleOAuth2Method{
						Scopes: []string{"https://www.googleapis.com/auth/userinfo.email"},
					},
				},
			},
		})
		return nil
	})
}

type authServerImpl struct {
	sidecar.UnimplementedAuthServer

	info          *sidecar.ServerInfo
	authenticator auth.Authenticator
}

// serverInfo returns information about the sidecar server to put into replies.
func (s *authServerImpl) serverInfo(ctx context.Context) *sidecar.ServerInfo {
	info := &sidecar.ServerInfo{
		SidecarService: s.info.SidecarService,
		SidecarJob:     s.info.SidecarJob,
		SidecarHost:    s.info.SidecarHost,
		SidecarVersion: s.info.SidecarVersion,
	}
	if db, _ := auth.GetDB(ctx); db != nil {
		info.AuthDbService, _ = db.GetAuthServiceURL(ctx)
		info.AuthDbRev = authdb.Revision(db)
	}
	return info
}

// Authenticate implements corresponding RPC method.
func (s *authServerImpl) Authenticate(ctx context.Context, req *sidecar.AuthenticateRequest) (*sidecar.AuthenticateResponse, error) {
	reqMeta, err := newRequestMetadata(req)
	if err != nil {
		return nil, err
	}

	rctx, err := s.authenticator.Authenticate(
		auth.ModifyConfig(ctx, func(cfg auth.Config) auth.Config {
			// This tells the auth library to use req.RemoteAddr().
			cfg.EndUserIP = nil
			// Do not expose frontend client ID of the side car server itself.
			cfg.FrontendClientID = nil
			return cfg
		}), reqMeta,
	)

	if err != nil {
		// Find the statuspb.Status if available. Otherwise use LUCI error tags.
		statuspb, ok := status.FromError(err)
		if !ok {
			code, ok := grpcutil.Tag.In(err)
			if !ok {
				if transient.Tag.In(err) {
					code = codes.Internal
				} else {
					code = codes.Unauthenticated
				}
			}
			statuspb = status.New(code, err.Error())
		}
		// Return internal errors as overall RPC errors to trigger a retry.
		if grpcutil.IsTransientCode(statuspb.Code()) {
			return nil, statuspb.Err()
		}
		// The rest is returned as a successful RPC reply that carries
		// an authentication error inside as a payload. `Authenticate` RPC itself
		// succeeded, it is passed credentials which are broken. Returning errors
		// this way (instead of just returning them as overall RPC status) allows to
		// distinguish invalid credentials inside AuthenticateResponse from invalid
		// credentials of the RPC itself.
		return &sidecar.AuthenticateResponse{
			Identity:   string(identity.AnonymousIdentity),
			ServerInfo: s.serverInfo(ctx),
			Outcome: &sidecar.AuthenticateResponse_Error{
				Error: statuspb.Proto(),
			},
		}, nil
	}

	user := auth.CurrentUser(rctx)
	resp := &sidecar.AuthenticateResponse{
		Identity:   string(user.Identity),
		ServerInfo: s.serverInfo(rctx),
	}

	switch user.Identity.Kind() {
	case identity.Anonymous:
		resp.Outcome = &sidecar.AuthenticateResponse_Anonymous_{
			Anonymous: &sidecar.AuthenticateResponse_Anonymous{},
		}
	case identity.User:
		resp.Outcome = &sidecar.AuthenticateResponse_User_{
			User: &sidecar.AuthenticateResponse_User{
				Email:    user.Email,
				Name:     user.Name,
				Picture:  user.Picture,
				ClientId: user.ClientID,
			},
		}
	case identity.Project:
		resp.Outcome = &sidecar.AuthenticateResponse_Project_{
			Project: &sidecar.AuthenticateResponse_Project{
				Project: user.Identity.Value(),
				Service: string(auth.GetState(rctx).PeerIdentity()),
			},
		}
	default:
		resp.Identity = string(identity.Anonymous)
		resp.Outcome = &sidecar.AuthenticateResponse_Error{
			Error: status.Newf(codes.Unauthenticated,
				"request was authenticated as %q which is an identity kind not "+
					"supported by the LUCI Sidecar server", user.Identity,
			).Proto(),
		}
	}

	return resp, nil
}

////////////////////////////////////////////////////////////////////////////////

// requestMetadata implements auth.RequestMetadata via given `req`.
type requestMetadata struct {
	req *sidecar.AuthenticateRequest
}

func newRequestMetadata(req *sidecar.AuthenticateRequest) (requestMetadata, error) {
	for _, kv := range req.Metadata {
		if len(kv.Key) <= 4 {
			continue
		}
		if strings.ToLower(kv.Key[:len(kv.Key)-4]) == "-bin" {
			if _, err := decodeBinMetadata(kv.Value); err != nil {
				return requestMetadata{}, status.Errorf(codes.InvalidArgument, "bad binary metadata %q: %s", kv.Key, err)
			}
		}
	}
	return requestMetadata{req}, nil
}

func (r requestMetadata) Host() string       { return r.req.Host }
func (r requestMetadata) RemoteAddr() string { return r.req.RemoteAddr }

func (r requestMetadata) Header(key string) string {
	key = strings.ToLower(key)
	for _, kv := range r.req.Metadata {
		if strings.ToLower(kv.Key) == key {
			if strings.HasSuffix(key, "-bin") {
				val, err := decodeBinMetadata(kv.Value)
				if err != nil {
					panic(err) // must not happen, r.req.Metadata was already validated
				}
				return string(val)
			}
			return kv.Value
		}
	}
	return ""
}

func (r requestMetadata) Cookie(key string) (*http.Cookie, error) {
	var cookies []string
	for _, kv := range r.req.Metadata {
		if strings.ToLower(kv.Key) == "cookie" {
			cookies = append(cookies, string(kv.Value))
		}
	}
	if len(cookies) == 0 {
		return nil, http.ErrNoCookie
	}
	return (&http.Request{Header: http.Header{"Cookie": cookies}}).Cookie(key)
}

func decodeBinMetadata(v string) ([]byte, error) {
	if len(v)%4 == 0 {
		// Input was padded, or padding was not necessary.
		return base64.StdEncoding.DecodeString(v)
	}
	return base64.RawStdEncoding.DecodeString(v)
}
