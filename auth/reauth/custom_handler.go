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
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"sync"
	"time"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
)

// helperEncoding is the base64 encoding used by signing helpers.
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
	var resp *helperResponse
	resp, err := h.authWithHelper(ctx, req)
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

func (h customSKHandler) authWithHelper(ctx context.Context, req *helperRequest) (*helperResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	logging.Debugf(ctx, "Attempting signing helper auth with request: %+v", req)
	interval := time.NewTicker(250 * time.Millisecond)
	defer interval.Stop()
	prompt := sync.OnceFunc(func() {
		fmt.Println("\nFollow the directions from your signing helper to authenticate.")
	})
	for {
		select {
		case <-ctx.Done():
			return nil, errors.Annotate(ctx.Err(), "signing helper auth").Err()
		case <-interval.C:
			resp, err := h.sendRequest(ctx, req)
			if err != nil {
				logging.Warningf(ctx, "Aborting signing helper auth due to unknown error: %s", err)
				return nil, errors.Annotate(err, "signing helper auth").Err()
			}
			if resp.Code == touchRequired {
				prompt()
				continue
			}
			if resp.Code != noError {
				logging.Warningf(ctx, "Aborting signing helper auth due to unknown error: %s", resp.Code)
				return nil, errors.Annotate(resp.Code, "signing helper auth").Err()
			}
			logging.Infof(ctx, "Got successful signing helper response")
			return resp, nil
		}
	}
}

func (h customSKHandler) sendRequest(ctx context.Context, req *helperRequest) (*helperResponse, error) {
	cmd := exec.CommandContext(ctx, h.pluginCmd())
	ereq, err := helperEncode(req)
	if err != nil {
		return nil, errors.Annotate(err, "customSKHandler.sendRequest").Err()
	}
	cmd.Stdin = bytes.NewReader(ereq)
	out, err := cmd.Output()
	if err != nil {
		var err2 *exec.ExitError
		if errors.As(err, &err2) {
			logging.Debugf(ctx, "signing helper stderr: %q", err2.Stderr)
		}
		return nil, errors.Annotate(err, "customSKHandler.sendRequest").Err()
	}
	resp, err := helperDecode(out)
	if err != nil {
		return nil, errors.Annotate(err, "customSKHandler.sendRequest").Err()
	}
	return resp, nil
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

func (c helperResultCode) Error() string {
	if c <= 0 {
		return fmt.Sprintf("signing helper result code %d", c)
	}
	return fmt.Sprintf("signing helper result code %x", int(c))
}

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

// helperHeaderOrder is the byte order for signing helper message headers.
var helperHeaderOrder = binary.LittleEndian

// helperEncode encodes JSON messages for signing helpers.
func helperEncode(v any) ([]byte, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return nil, errors.Annotate(err, "helperEncode").Err()
	}
	if len(body) > math.MaxUint32 {
		return nil, errors.Reason("helperEncode: body too big").Err()
	}
	msg := make([]byte, len(body)+4)
	if _, err = binary.Encode(msg[:4], helperHeaderOrder, uint32(len(body))); err != nil {
		return nil, errors.Annotate(err, "helperEncode").Err()
	}
	copy(msg[4:], body)
	return msg, nil
}

// helperDecode decodes JSON messages from signing helpers.
func helperDecode(d []byte) (*helperResponse, error) {
	if len(d) < 4 {
		return nil, errors.Reason("helperDecode: input too short").Err()
	}
	var bodyLen uint32
	n, err := binary.Decode(d[:4], helperHeaderOrder, &bodyLen)
	if err != nil {
		return nil, errors.Annotate(err, "helperDecode").Err()
	}
	if n != 4 {
		panic(fmt.Sprintf("read unexpected number of header bytes %d", n))
	}
	if int(bodyLen) != len(d)-4 {
		return nil, errors.Reason("helperDecide: message declared %d length, but actual length is %d (with 4 bytes header)", bodyLen, len(d)).Err()
	}
	var resp helperResponse
	if err := json.Unmarshal(d[4:], &resp); err != nil {
		return nil, errors.Annotate(err, "helperDecode").Err()
	}
	return &resp, nil
}

func sha256hash(s string) []byte {
	h := sha256.New()
	h.Write([]byte(s))
	return h.Sum(nil)
}
