// Copyright 2025 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"crypto/sha256"
	"encoding/json"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"
	"github.com/keys-pub/go-libfido2"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/common/webauthn"
)

func TestFIDO2Encoding(t *testing.T) {
	t.Parallel()

	t.Run("WebAuthn request to assertOpts", func(t *testing.T) {
		t.Parallel()
		t.Run("typical request", func(t *testing.T) {
			t.Parallel()
			origin := "https://login.example.com"
			rpID := "example.com"
			challenge := "base64encodedstr"

			credID1 := []byte("cred1")
			credID2 := []byte("cred2")
			timeoutMillis := 10000
			wreq := webauthn.GetAssertionRequest{
				Origin: origin,
				RequestData: webauthn.GetAssertionRequestData{
					RPID:      rpID,
					Challenge: challenge,
					AllowCredentials: []webauthn.PublicKeyCredentialDescriptor{
						{ID: webauthn.Base64Encoding.EncodeToString(credID1)},
						{ID: webauthn.Base64Encoding.EncodeToString(credID2)},
					},
					TimeoutMillis: timeoutMillis,
				},
			}
			out, err := newAssertOptsFromWebAuthn(wreq)
			assert.NoErr(t, err)
			assert.Loosely(t, out, should.NotBeNil)
			assert.Loosely(t, out.timeout, should.Equal(time.Duration(timeoutMillis)*time.Millisecond))
			assert.Loosely(t, out.rpID, should.Equal(rpID))
			assert.Loosely(t, out.credentialIDs, should.Match([][]byte{credID1, credID2}))

			// ClientData matches what we want.
			expectedClientData := webauthn.ClientData{
				Type:        "webauthn.get",
				Challenge:   challenge,
				Origin:      origin,
				CrossOrigin: false,
			}
			var gotClientData webauthn.ClientData
			assert.NoErr(t, json.Unmarshal(out.clientDataJSON, &gotClientData))
			assert.Loosely(t, gotClientData, should.Match(expectedClientData))

			// clientDataHash can be obtained.
			expectedHash := sha256.Sum256(out.clientDataJSON)
			assert.That(t, out.clientDataHash(), should.Match(expectedHash[:]))

			// FIDO2 assertion options are filled in correctly.
			assert.That(t, out.opts.UP, should.Equal(libfido2.True))
			assert.That(t, out.opts.UV, should.Equal(libfido2.Default))

			// WebAuthn extensions are ignore.
			assert.Loosely(t, out.opts.Extensions, should.HaveLength(0))
		})

		t.Run("default timeout", func(t *testing.T) {
			t.Parallel()
			wreq := webauthn.GetAssertionRequest{
				Origin: "https://login.example.com",
				RequestData: webauthn.GetAssertionRequestData{
					RPID:      "example.com",
					Challenge: "abcd",
					AllowCredentials: []webauthn.PublicKeyCredentialDescriptor{
						{ID: webauthn.Base64Encoding.EncodeToString([]byte("cred"))},
					},
				},
			}
			out, err := newAssertOptsFromWebAuthn(wreq)
			assert.NoErr(t, err)
			assert.Loosely(t, out, should.NotBeNil)
			assert.Loosely(t, out.timeout, should.BeGreaterThan(0))
		})

		t.Run("bad credential id encoding", func(t *testing.T) {
			t.Parallel()
			wreq := webauthn.GetAssertionRequest{
				Origin: "https://login.example.com",
				RequestData: webauthn.GetAssertionRequestData{
					RPID:      "example.com",
					Challenge: "abcd",
					AllowCredentials: []webauthn.PublicKeyCredentialDescriptor{
						{ID: "!! NOT BASE64 ENCODED !!"},
					},
				},
			}
			out, err := newAssertOptsFromWebAuthn(wreq)
			assert.ErrIsLike(t, err, "base64")
			assert.Loosely(t, out, should.BeNil)
		})
	})

	t.Run("libfido.Assertion to WebAuthn", func(t *testing.T) {
		t.Parallel()
		t.Run("typical assertion", func(t *testing.T) {
			t.Parallel()

			// Typical authenticator data is a CBOR encoded byte array
			authDataRaw := []byte{0xca, 0xfe}
			authDataCBOR := [4]byte{
				0x58, // CBOR header
				0x02, // length
			}
			copy(authDataCBOR[2:], authDataRaw)

			assertion := libfido2.Assertion{
				AuthDataCBOR: authDataCBOR[:],
				CredentialID: []byte("cred"),
				Sig:          []byte("sig"),
			}

			clientDataJSON := []byte(`{"type":"webauthn.get","challenge":"abcd","origin":"https://example.com"}`)

			gotResp, err := toWebAuthnResponseData(assertion, clientDataJSON)
			assert.NoErr(t, err)

			expectedResp := webauthn.GetAssertionResponseData{
				Type: "public-key",
				ID:   webauthn.Base64Encoding.EncodeToString(assertion.CredentialID),
				Response: webauthn.AuthenticatorAssertionResponse{
					AuthenticatorData: webauthn.Base64Encoding.EncodeToString(authDataRaw),
					ClientData:        webauthn.Base64Encoding.EncodeToString(clientDataJSON),
					Signature:         webauthn.Base64Encoding.EncodeToString(assertion.Sig),
				},
				AuthenticatorAttachemnt: "cross-platform",
			}

			assert.Loosely(t, *gotResp, should.Match(expectedResp))
		})

		t.Run("fail non-byte CBOR types", func(t *testing.T) {
			t.Parallel()

			uint32CBOR, err := cbor.Marshal(uint32(1234))
			assert.NoErr(t, err)
			textCBOR, err := cbor.Marshal("abcd")
			assert.NoErr(t, err)
			mapCBOR, err := cbor.Marshal(map[string]any{
				"key1": "value",
				"key2": []byte{0x01, 0x02},
			})
			assert.NoErr(t, err)
			floatCBOR, err := cbor.Marshal(float32(1.0))
			assert.NoErr(t, err)

			nonByteArrayCBORCases := []struct {
				name    string
				payload []byte
			}{
				{"uint32", uint32CBOR},
				{"text", textCBOR},
				{"map", mapCBOR},
				{"float", floatCBOR},
			}

			for _, c := range nonByteArrayCBORCases {
				a := libfido2.Assertion{
					AuthDataCBOR: c.payload,
					CredentialID: []byte("test-credential-id"),
					Sig:          []byte("test-signature"),
				}
				clientDataJSON := []byte(`{"type":"webauthn.get","challenge":"abcd","origin":"https://example.com"}`)
				got, err := toWebAuthnResponseData(a, clientDataJSON)
				assert.ErrIsLike(t, err, "cbor: cannot unmarshal")
				assert.ErrIsLike(t, err, "into Go value of type []uint8")
				assert.Loosely(t, got, should.BeNil)
			}
		})
	})
}
