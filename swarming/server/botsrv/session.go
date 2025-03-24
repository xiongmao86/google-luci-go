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

package botsrv

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/logging"

	internalspb "go.chromium.org/luci/swarming/proto/internals"
	"go.chromium.org/luci/swarming/server/botsession"
	"go.chromium.org/luci/swarming/server/hmactoken"
)

// CheckSessionToken deserializes the session token, checks the session has all
// necessary fields set and it hasn't expired yet.
//
// Returns gRPC errors. All errors indicate there's something wrong with the
// token (i.e. transient errors are impossible). May return both a session and
// an error (in case it managed to deserialize the session, but it is broken).
func CheckSessionToken(tok []byte, secret *hmactoken.Secret, now time.Time) (*internalspb.Session, error) {
	session, err := botsession.Unmarshal(tok, secret)
	if err != nil {
		return nil, status.Errorf(codes.Unauthenticated, "failed to verify or deserialize session token: %s", err)
	}

	// Verify the session has all necessary fields to avoid random panics if
	// the session is broken for whatever reason (which should not happen).
	var brokenErr string
	switch {
	case session.BotId == "":
		brokenErr = "no bot_id"
	case session.SessionId == "":
		brokenErr = "no session_id"
	case session.Expiry == nil:
		brokenErr = "no expiry"
	case session.BotConfig == nil:
		brokenErr = "no bot_config"
	case session.LastSeenConfig == nil:
		brokenErr = "no last_seen_config"
	}
	if brokenErr != "" {
		return session, status.Errorf(codes.Internal, "session proto is broken: %s", brokenErr)
	}

	// Check expiration time. It is occasionally bumped by various backend
	// handlers.
	if dt := now.Sub(session.Expiry.AsTime()); dt > 0 {
		return session, status.Errorf(codes.Unauthenticated, "session token has expired %s ago", dt)
	}

	return session, nil
}

// LogSession logs some session fields (usually on errors).
func LogSession(ctx context.Context, session *internalspb.Session) {
	logging.Infof(ctx, "Bot ID: %s", session.BotId)
	logging.Infof(ctx, "Session ID: %s", session.SessionId)
	logging.Infof(ctx, "RBE session: %s", session.RbeBotSessionId)
	if session.DebugInfo != nil {
		logging.Infof(ctx, "Session age: %s", clock.Now(ctx).Sub(session.DebugInfo.Created.AsTime()))
		logging.Infof(ctx, "Session by: %s, %s", session.DebugInfo.SwarmingVersion, session.DebugInfo.RequestId)
	}
	if cfgDbg := session.BotConfig.GetDebugInfo(); cfgDbg != nil {
		logging.Infof(ctx, "Config snapshot age: %s", clock.Now(ctx).Sub(cfgDbg.Created.AsTime()))
		logging.Infof(ctx, "Config snapshot by: %s, %s", cfgDbg.SwarmingVersion, cfgDbg.RequestId)
	}
}
