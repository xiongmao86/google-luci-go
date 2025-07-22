// Copyright 2025 The LUCI Authors.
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
	"testing"

	"github.com/marshallbrekka/go-u2fhost"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/common/webauthn"
)

func TestWebAuthnToU2FRequests(t *testing.T) {
	t.Parallel()

	t.Run("valid request", func(t *testing.T) {
		t.Parallel()
		req := &webauthn.GetAssertionRequest{
			Origin: "https://example.com",
			RequestData: webauthn.GetAssertionRequestData{
				Challenge: "some-challenge",
				AllowCredentials: []webauthn.PublicKeyCredentialDescriptor{
					{ID: "key-handle-1"},
					{ID: "key-handle-2"},
				},
				Extensions: map[string]any{
					"appid": "https://example.com",
				},
			},
		}
		u2fReqs, err := webAuthnToU2FRequests(req)
		assert.Loosely(t, err, should.BeNil)
		assert.Loosely(t, len(u2fReqs), should.Equal(2))
		assert.Loosely(t, u2fReqs[0], should.Match(u2fhost.AuthenticateRequest{
			Challenge: "some-challenge",
			Facet:     "https://example.com",
			AppId:     "https://example.com",
			KeyHandle: "key-handle-1",
		}))
		assert.Loosely(t, u2fReqs[1], should.Match(u2fhost.AuthenticateRequest{
			Challenge: "some-challenge",
			Facet:     "https://example.com",
			AppId:     "https://example.com",
			KeyHandle: "key-handle-2",
		}))
	})

	t.Run("missing appid", func(t *testing.T) {
		t.Parallel()
		req := &webauthn.GetAssertionRequest{
			RequestData: webauthn.GetAssertionRequestData{
				Extensions: map[string]any{},
			},
		}
		_, err := webAuthnToU2FRequests(req)
		assert.Loosely(t, err, should.NotBeNil)
		assert.Loosely(t, err.Error(), should.Equal("missing appid in extensions"))
	})

	t.Run("appid not a string", func(t *testing.T) {
		t.Parallel()
		req := &webauthn.GetAssertionRequest{
			RequestData: webauthn.GetAssertionRequestData{
				Extensions: map[string]any{
					"appid": 123,
				},
			},
		}
		_, err := webAuthnToU2FRequests(req)
		assert.Loosely(t, err, should.NotBeNil)
		assert.Loosely(t, err.Error(), should.Equal("appid is not a string"))
	})

	t.Run("no credentials", func(t *testing.T) {
		t.Parallel()
		req := &webauthn.GetAssertionRequest{
			RequestData: webauthn.GetAssertionRequestData{
				AllowCredentials: []webauthn.PublicKeyCredentialDescriptor{},
				Extensions: map[string]any{
					"appid": "https://example.com",
				},
			},
		}
		u2fReqs, err := webAuthnToU2FRequests(req)
		assert.Loosely(t, err, should.BeNil)
		assert.Loosely(t, len(u2fReqs), should.Equal(0))
	})
}

func TestU2FToWebAuthnResponse(t *testing.T) {
	t.Parallel()
	u2fResp := &u2fhost.AuthenticateResponse{
		ClientData:        "ronova-_",
		SignatureData:     "istaroth-_",
		KeyHandle:         "dalian-__A",
		AuthenticatorData: "naberius-_",
	}
	webAuthnResp, err := u2fToWebAuthnResponse(u2fResp)
	assert.Loosely(t, err, should.BeNil)
	assert.Loosely(t, webAuthnResp, should.Match(&webauthn.GetAssertionResponse{
		Type: "getResponse",
		ResponseData: webauthn.GetAssertionResponseData{
			Type: "public-key",
			ID:   "dalian+//A==",
			Response: webauthn.AuthenticatorAssertionResponse{
				ClientData:        "ronova+/",
				AuthenticatorData: "naberius+w==",
				Signature:         "istaroth+w==",
			},
		},
	}))
}
