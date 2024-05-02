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

// Package reauth implements Reauth API support.
package reauth

import (
	"context"

	"go.chromium.org/luci/common/errors"
	"golang.org/x/oauth2"
)

const (
	// Scope for using Reauth API.
	Scope = "https://www.googleapis.com/auth/accounts.reauth"

	tokenURI     = "https://oauth2.googleapis.com/token"
	reauthOrigin = "https://accounts.google.com"

	runChallengeLimit = 5
)

// GetRAPT performs reauth and returns the proof.
//
// The caller must set the Reauth [Scope] (and only that) for
// [oauth2.TokenSource].
// This should always be assumed to require user interaction.
func GetRAPT(ctx context.Context, src oauth2.TokenSource) (string, error) {
	httpClient := oauth2.NewClient(ctx, src)
	sr, err := startSession(ctx, httpClient)
	if err != nil {
		return "", errors.Annotate(err, "GetRAPT").Err()
	}
	for range runChallengeLimit {
		switch r := sr.RejectionReason; r {
		case "REAUTH_REJECTION_REASON_UNSPECIFIED", "":
		default:
			return "", errors.Reason("GetRAPT: reauth rejected with %q", r).Err()
		}
		switch s := sr.Status; s {
		case "AUTHENTICATED":
			return sr.EncodedRAPT, nil
		case "CHALLENGE_REQUIRED", "CHALLENGE_PENDING":
		default:
			return "", errors.Reason("GetRAPT: unexpected reauth status %q", s).Err()
		}

		c, ok := nextReadyChallenge(sr.Challenges)
		if !ok {
			return "", errors.Reason("GetRAPT: no ready challenges").Err()
		}
		h, ok := challengeHandlers(reauthOrigin)[c.ChallengeType]
		if !ok {
			return "", errors.Reason("GetRAPT: unsupported challenge type %q", c.ChallengeType).Err()
		}
		if !h.IsAvailable() {
			return "", errors.Reason("GetRAPT: handler %T reports itself not available", h).Err()
		}
		pr, err := h.Handle(ctx, c)
		if err != nil {
			return "", errors.Annotate(err, "GetRAPT").Err()
		}
		req := &continueRequest{
			Action:      "RESPOND",
			ChallengeID: c.ChallengeID,
			Response:    pr,
		}
		sr, err = continueSession(ctx, httpClient, sr.SessionID, req)
		if err != nil {
			return "", errors.Annotate(err, "GetRAPT").Err()
		}
	}
	return "", errors.Reason("GetRAPT: exceeded challenge limit").Err()
}

func RefreshWithRAPT(ctx context.Context, cfg *oauth2.Config, tok *oauth2.Token, rapt string) error {
	if tok.RefreshToken == "" {
		return errors.Reason("RefreshWithRAPT: missing refresh token").Err()
	}
	// v := url.Values{
	// 	"grant_type":    {"refresh_token"},
	// 	"refresh_token": {tok.RefreshToken},
	// }
	panic("XXXXXXXXXXXXXXX")
}

func nextReadyChallenge(c []challenge) (challenge, bool) {
	for _, c := range c {
		if c.Status != "READY" {
			continue
		}
		return c, true
	}
	return challenge{}, false
}
