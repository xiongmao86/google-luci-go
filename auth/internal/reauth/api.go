// Copyright 2024 The LUCI Authors.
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
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"golang.org/x/oauth2"
)

const (
	// sessionAPI = "https://reauth.googleapis.com/v2/sessions"
	// XXXXXXXXXXXXXX dev
	sessionAPI               = "https://dev-reauth-test.corp.googleapis.com/v2/sessions"
	startSessionURI          = sessionAPI + ":start"
	continueSessionURIFormat = sessionAPI + "/%s:continue"
)

var startSessionBody = sync.OnceValue(func() string {
	type ReauthConfig struct {
		ProofTokenLifetimeSec int64 `json:"proofTokenLifetimeSec"`
	}
	b := struct {
		SupportedChallengeTypes []string     `json:"supportedChallengeTypes"`
		ReauthConfig            ReauthConfig `json:"reauthConfig"`
	}{
		SupportedChallengeTypes: []string{"SECURITY_KEY"},
		ReauthConfig: ReauthConfig{
			ProofTokenLifetimeSec: int64(20 * time.Hour / time.Second),
		},
	}
	d, err := json.Marshal(b)
	if err != nil {
		panic(err)
	}
	return string(d)
})

func startSession(ctx context.Context, c *http.Client) (*sessionResponse, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", startSessionURI, strings.NewReader(startSessionBody()))
	if err != nil {
		// This should only happen due to coding errors.
		panic(err)
	}
	req.Header.Add("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return nil, errors.Annotate(err, "start reauth session").Err()
	}
	sr, err := handleSessionResponse(ctx, resp)
	if err != nil {
		return nil, errors.Annotate(err, "start reauth session").Err()
	}
	return sr, nil
}

func handleSessionResponse(ctx context.Context, resp *http.Response) (*sessionResponse, error) {
	if resp.StatusCode != 200 {
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			logging.Debugf(ctx, "Error reading reauth session response body: %v", err)
		}
		logging.Debugf(ctx, "Got reauth session response body: %q", string(body))
		return nil, errors.Reason("unexpected HTTP status %d", resp.StatusCode).Err()
	}
	content, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if content != "application/json" {
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			logging.Debugf(ctx, "Error reading reauth session response body: %v", err)
		}
		logging.Debugf(ctx, "Got reauth session response body: %q", string(body))
		return nil, errors.Reason("unexpected response content type %q", content).Err()
	}
	var sr sessionResponse
	if err := json.NewDecoder(resp.Body).Decode(&sr); err != nil {
		return nil, err
	}
	return &sr, nil
}

type sessionResponse struct {
	Status          string      `json:"status"`
	SessionID       string      `json:"sessionId"`
	EncodedRAPT     string      `json:"encodedProofOfReauthToken"`
	Challenges      []challenge `json:"challenges"`
	RejectionReason string      `json:"reauthRejectionReason"`
}

type challenge struct {
	Status        string     `json:"status"`
	ChallengeID   int        `json:"challengeId"`
	ChallengeType string     `json:"challengeType"`
	SecurityKey   skProposal `json:"securityKey"`
}

type skProposal struct {
	AppID            string            `json:"applicationId"`
	RelyingPartyID   string            `json:"relyingPartyId"`
	DeviceChallenges []deviceChallenge `json:"challenges"`
}

type deviceChallenge struct {
	KeyHandle []byte `json:"keyHandle"`
	Challenge []byte `json:"challenge"`
}

func continueSession(ctx context.Context, c *http.Client, sessionID string, req *continueRequest) (*sessionResponse, error) {
	b, err := json.Marshal(req)
	if err != nil {
		return nil, errors.Annotate(err, "continue reauth session").Err()
	}
	uri := fmt.Sprintf(continueSessionURIFormat, sessionID)
	httpReq, err := http.NewRequestWithContext(ctx, "GET", uri, bytes.NewReader(b))
	if err != nil {
		// This should only happen due to coding errors.
		panic(err)
	}
	httpReq.Header.Add("Content-Type", "application/json")
	resp, err := c.Do(httpReq)
	if err != nil {
		return nil, errors.Annotate(err, "continue reauth session").Err()
	}
	sr, err := handleSessionResponse(ctx, resp)
	if err != nil {
		return nil, errors.Annotate(err, "start reauth session").Err()
	}
	return sr, nil
}

type continueRequest struct {
	Action      string        `json:"action"`
	ChallengeID int           `json:"challengeId"`
	Response    proposalReply `json:"proposalResponse"`
}

type proposalReply struct {
	Credential  string  `json:"credential"`
	SecurityKey skReply `json:"securityKey"`
	// We don't need to support this right now.
	Passkey any `json:"passkey"`
}

type skReply struct {
	AppID             string `json:"applicationId"`
	ClientData        []byte `json:"clientData"`
	SignatureData     []byte `json:"signatureData"`
	KeyHandle         []byte `json:"keyHandle"`
	ReplyType         string `json:"securityKeyReplyType"`
	AuthenticatorData []byte `json:"authenticatorData"`
}

// RefreshWithRAPT gets a new OAuth access token using a RAPT.
//
// The given [http.Client] should NOT be from [oauth2.NewClient] or
// [oauth2.Config.Client].
func RefreshWithRAPT(ctx context.Context, c *http.Client, cfg *oauth2.Config, tok *oauth2.Token, rapt string) (*oauth2.Token, error) {
	if tok.RefreshToken == "" {
		return nil, errors.Reason("RefreshWithRAPT: missing refresh token").Err()
	}
	v := url.Values{
		"client_id":     {cfg.ClientID},
		"client_secret": {cfg.ClientSecret},
		"grant_type":    {"refresh_token"},
		"rapt":          {rapt},
		"refresh_token": {tok.RefreshToken},
	}
	req, err := http.NewRequestWithContext(ctx, "POST", cfg.Endpoint.TokenURL, strings.NewReader(v.Encode()))
	if err != nil {
		// This should only happen due to coding errors.
		panic(err)
	}
	req.Header.Add("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.Do(req)
	if err != nil {
		return nil, errors.Annotate(err, "RefreshWithRAPT").Err()
	}
	if resp.StatusCode != 200 {
		return nil, errors.Reason("RefreshWithRAPT: unexpected HTTP status %d", resp.StatusCode).Err()
	}
	logging.Debugf(ctx, "RefreshWithRAPT: Got response content type %q", resp.Header.Get("Content-Type"))
	// XXXXXXXXXXXX Figure out content type
	copy := *tok
	tok = &copy
	panic("XXXXXXXXXXXXXXX")
}
