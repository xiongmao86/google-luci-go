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

package reauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
)

// helperEncoding is the encoding used by signing helpers.
var helperEncoding = base64.RawURLEncoding

// A customSKHandler supports U2F challenge via an external tool.
//
// The signing plugin should implement the following interface:
//
// Communication occurs over stdin/stdout, and messages are both sent and
// received in the form:
//
//	[4 bytes - payload size (little-endian)][variable bytes - json payload]
//
// Signing Request JSON
//
//	{
//	  "type": "sign_helper_request",
//	  "signData": [{
//	      "keyHandle": <url-safe base64-encoded key handle>,
//	      "appIdHash": <url-safe base64-encoded SHA-256 hash of application ID>,
//	      "challengeHash": <url-safe base64-encoded SHA-256 hash of ClientData>,
//	      "version": U2F protocol version (usually "U2F_V2")
//	      },...],
//	  "timeoutSeconds": <security key touch timeout>
//	}
//
// Signing Response JSON
//
//	{
//	  "type": "sign_helper_reply",
//	  "code": <result code>.
//	  "errorDetail": <text description of error>,
//	  "responseData": {
//	    "appIdHash": <url-safe base64-encoded SHA-256 hash of application ID>,
//	    "challengeHash": <url-safe base64-encoded SHA-256 hash of ClientData>,
//	    "keyHandle": <url-safe base64-encoded key handle>,
//	    "version": <U2F protocol version>,
//	    "signatureData": <url-safe base64-encoded signature>
//	  }
//	}
//
// Possible response error codes are:
//
//	NoError            = 0
//	UnknownError       = -127
//	TouchRequired      = 0x6985
//	WrongData          = 0x6a80
type customSKHandler struct {
	facetID string
}

func (customSKHandler) pluginCmd() string {
	return os.Getenv("SK_SIGNING_PLUGIN")
}

func (h customSKHandler) IsAvailable() bool {
	return h.pluginCmd() != ""
}

func (h customSKHandler) Handle(ctx context.Context, c challenge) (proposalReply, error) {
	logger := logging.Get(ctx)
	logger.Debugf("Starting customSKHandler.Handle")
	defer logger.Debugf("Exiting customSKHandler.Handle")
	if id := c.SecurityKey.AppID; id != reauthAppID {
		return proposalReply{}, errors.Reason("customSKHandler: bad AppId %q", id).Err()
	}
	dc := c.SecurityKey.DeviceChallenges
	if len(dc) == 0 {
		return proposalReply{}, errors.Reason("customSKHandler: no device challenges available").Err()
	}
	sd := make([]helperSignData, len(dc))
	appIDHash := helperEncoding.EncodeToString(sha256hash(c.SecurityKey.AppID))
	for i := range dc {
		sd[i] = helperSignData{
			AppIDHash:     appIDHash,
			ChallengeHash: helperEncoding.EncodeToString(dc[i].Challenge),
			KeyHandle:     helperEncoding.EncodeToString(dc[i].KeyHandle),
			Version:       "U2F_V2",
		}
	}
	req := &helperRequest{
		Type:        "sign_helper_request",
		SignData:    sd,
		TimeoutSecs: 30,
	}
	resp, err := h.sendRequest(ctx, req)
	if err != nil {
		return proposalReply{}, errors.Annotate(err, "customSKHandler").Err()
	}
	rd := resp.ResponseData
	var clientData []byte
	var signatureData []byte
	var keyHandle []byte
	clientData, err = json.Marshal(helperClientData{
		Type:      "navigator.id.getAssertion",
		Challenge: rd.ChallengeHash,
		Origin:    c.SecurityKey.AppID,
	})
	if err != nil {
		return proposalReply{}, errors.Annotate(err, "customSKHandler: make client data").Err()
	}
	signatureData, err = u2fEncoding.DecodeString(rd.SignatureData)
	if err != nil {
		return proposalReply{}, errors.Annotate(err, "customSKHandler: decode response").Err()
	}
	keyHandle, err = u2fEncoding.DecodeString(rd.KeyHandle)
	if err != nil {
		return proposalReply{}, errors.Annotate(err, "customSKHandler: decode response").Err()
	}
	return proposalReply{
		SecurityKey: skReply{
			AppID:         c.SecurityKey.AppID,
			ClientData:    clientData,
			SignatureData: signatureData,
			KeyHandle:     keyHandle,
			ReplyType:     "U2F",
		},
	}, nil
}

func (h customSKHandler) sendRequest(ctx context.Context, req *helperRequest) (*helperResponse, error) {
	panic("Not implemented yet")
}

// A helperRequest is a request to a signing helper.
type helperRequest struct {
	Type        string           `json:"type"`
	SignData    []helperSignData `json:"signData"`
	TimeoutSecs int              `json:"timeoutSeconds"`
}

type helperSignData struct {
	AppIDHash     string `json:"appIdHash"`
	ChallengeHash string `json:"challengeHash"`
	KeyHandle     string `json:"keyHandle"`
	Version       string `json:"version"`
}

// A helperResponse is a response from a signing helper.
type helperResponse struct {
	Type         string             `json:"type"`
	Code         helperResultCode   `json:"code"`
	ErrorDetail  string             `json:"errorDetail"`
	ResponseData helperResponseData `json:"responseData"`
}

type helperResultCode int

const (
	noError       helperResultCode = 0
	touchRequired helperResultCode = 0x6985
)

type helperResponseData struct {
	AppIDHash     string `json:"appIdHash"`
	ChallengeHash string `json:"challengeHash"`
	KeyHandle     string `json:"keyHandle"`
	Version       string `json:"version"`
	SignatureData string `json:"signatureData"`
}

type helperClientData struct {
	Type      string `json:"typ"`
	Challenge string `json:"challenge"`
	Origin    string `json:"origin"`
}

func sha256hash(s string) []byte {
	h := sha256.New()
	h.Write([]byte(s))
	return h.Sum(nil)
}
