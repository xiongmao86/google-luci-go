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
	"net/http"
	"strings"

	"go.chromium.org/luci/common/errors"
)

const (
	startSessionURI          = "https://reauth.googleapis.com/v2/sessions:start"
	continueSessionURIFormat = "https://reauth.googleapis.com/v2/sessions/%s:continue"

	startSessionBody = `{"supported_challenge_types": ["SECURITY_KEY"]}`
)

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
	sr, err := handleSessionResponse(resp)
	if err != nil {
		return nil, errors.Annotate(err, "start reauth session").Err()
	}
	return sr, nil
}

func handleSessionResponse(resp *http.Response) (*sessionResponse, error) {
	if resp.StatusCode != 200 {
		return nil, errors.Reason("unexpected HTTP status %d", resp.StatusCode).Err()
	}
	var sr sessionResponse
	if err := json.NewDecoder(resp.Body).Decode(&sr); err != nil {
		return nil, errors.Annotate(err, "start reauth session").Err()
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
	sr, err := handleSessionResponse(resp)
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
