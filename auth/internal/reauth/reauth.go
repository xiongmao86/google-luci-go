// Copyright 2022 The LUCI Authors.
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

// Package reauth implements Reauth API support.
package reauth

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"go.chromium.org/luci/common/errors"
	"golang.org/x/oauth2"
)

const (
	tokenURI                 = "https://oauth2.googleapis.com/token"
	startSessionURI          = "https://reauth.googleapis.com/v2/sessions:start"
	continueSessionURIFormat = "https://reauth.googleapis.com/v2/sessions/%s:continue"

	reauthScope = "https://www.googleapis.com/auth/accounts.reauth"

	startSessionBody = `{"supported_challenge_types": ["SECURITY_KEY"]}`
)

// GetRAPT performs reauth and returns the proof.
//
// This should always be assumed to require user interaction.
func GetRAPT(ctx context.Context, cfg *oauth2.Config, tok *oauth2.Token) (string, error) {
	src := reauthTokenSource(ctx, *cfg, tok)
	c := oauth2.NewClient(ctx, src)
	sr, err := startSession(ctx, c)
	if err != nil {
		return "", errors.Annotate(err, "GetRAPT").Err()
	}
	if sr.status == "AUTHENTICATED" {
		return sr.encodedRAPT, nil
	}
	for _, c := range sr.challenges {

	}
	panic("XXXXXXXXXXXXXXXXX")
}

// reauthTokenSource returns a TokenSource for performing reauth.
//
// [oauth2.Config] is passed by value because we modify its scopes.
func reauthTokenSource(ctx context.Context, cfg oauth2.Config, prev *oauth2.Token) oauth2.TokenSource {
	// Don't modify the previous scopes because it will cause aliasing bugs.
	cfg.Scopes = []string{reauthScope}
	return cfg.TokenSource(ctx, prev)
}

func startSession(ctx context.Context, c *http.Client) (*sessionResponse, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", startSessionURI, strings.NewReader(startSessionBody))
	if err != nil {
		// This should only happen due to coding errors.
		panic(err)
	}
	req.Header.Add("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return nil, errors.Annotate(err, "start reauth session").Err()
	}
	if resp.StatusCode != 200 {
		return nil, errors.Reason("start reauth session: unexpected HTTP status %d", resp.StatusCode).Err()
	}
	var sr sessionResponse
	if err := json.NewDecoder(resp.Body).Decode(&sr); err != nil {
		return nil, errors.Annotate(err, "start reauth session").Err()
	}
	if sr.status != "CHALLENGE_REQUIRED" {
		return nil, errors.Reason("start reauth session: unexpected response status %q", sr.status).Err()
	}
	return &sr, nil
}

type sessionResponse struct {
	status      string      `json:"status"`
	sessionID   string      `json:"session_id"`
	encodedRAPT string      `json:"encoded_proof_of_reauth_token"`
	challenges  []challenge `json:"challenges"`
}

type challenge struct {
	status        string     `json:"status"`
	challengeID   int        `json:"challenge_id"`
	challengeType string     `json:"challenge_type"`
	securityKey   skProposal `json:"security_key"`
}

type skProposal struct {
	appID            string            `json:"application_id"`
	relyingPartyID   string            `json:"relying_party_id"`
	deviceChallenges []deviceChallenge `json:"challenges"`
}

type deviceChallenge struct {
	keyHandle []byte `json:"key_handle"`
	challenge []byte `json:"challenge"`
}
