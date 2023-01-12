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

// Package RBE implements communication with RBE server.
package rbe

import (
	"context"
	"time"

	statuspb "google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/grpc/grpcmon"
	"go.chromium.org/luci/server/auth"

	"go.chromium.org/luci/swarming/internal/remoteworkers"
	internalspb "go.chromium.org/luci/swarming/proto/internals"
	"go.chromium.org/luci/swarming/server/botsrv"
	"go.chromium.org/luci/swarming/server/hmactoken"
)

// SessionServer serves handlers for creating and updating RBE session.
type SessionServer struct {
	rbe        remoteworkers.BotsClient
	hmacSecret *hmactoken.Secret // to generate session tokens
}

// NewSessionServer creates a new session server by dialing the RBE backend.
func NewSessionServer(ctx context.Context, hmacSecret *hmactoken.Secret) (*SessionServer, error) {
	creds, err := auth.GetPerRPCCredentials(ctx,
		auth.AsSelf,
		auth.WithScopes(auth.CloudOAuthScopes...),
	)
	if err != nil {
		return nil, errors.Annotate(err, "failed to get credentials").Err()
	}

	logging.Infof(ctx, "Dialing the RBE backend...")
	conn, err := grpc.DialContext(ctx, "remotebuildexecution.googleapis.com:443",
		grpc.WithTransportCredentials(credentials.NewTLS(nil)),
		grpc.WithPerRPCCredentials(creds),
		grpc.WithBlock(),
		grpcmon.WithClientRPCStatsMonitor(),
	)
	if err != nil {
		return nil, errors.Annotate(err, "failed to dial RBE backend").Err()
	}

	return &SessionServer{
		rbe:        remoteworkers.NewBotsClient(conn),
		hmacSecret: hmacSecret,
	}, nil
}

////////////////////////////////////////////////////////////////////////////////
// CreateBotSession handler.

// CreateBotSessionRequest is a body of `/bot/rbe/session/create` request.
type CreateBotSessionRequest struct {
	// PollToken is a token produced by Python server in `/bot/poll`. Required.
	PollToken []byte `json:"poll_token"`
	// Dimensions is dimensions reported by the bot. Required.
	Dimensions map[string][]string `json:"dimensions"`
}

func (r *CreateBotSessionRequest) ExtractPollToken() []byte               { return r.PollToken }
func (r *CreateBotSessionRequest) ExtractSessionToken() []byte            { return nil }
func (r *CreateBotSessionRequest) ExtractDimensions() map[string][]string { return r.Dimensions }

type CreateBotSessionResponse struct {
	// SessionToken is a freshly produced session token.
	SessionToken []byte `json:"session_token"`
	// SessionExpiry is when the token expires, as Unix timestamp in seconds.
	SessionExpiry int64 `json:"session_expiry"`
	// SessionID is an RBE bot session ID as encoded in the token, for bot logs.
	SessionID string `json:"session_id"`
}

// CreateBotSession is an RPC handler that creates a new bot session.
func (srv *SessionServer) CreateBotSession(ctx context.Context, body *CreateBotSessionRequest, r *botsrv.Request) (botsrv.Response, error) {
	// Actually open the session. This should not block, since we aren't picking
	// up any tasks yet (indicated by INITIALIZING status).
	session, err := srv.rbe.CreateBotSession(ctx, &remoteworkers.CreateBotSessionRequest{
		Parent:     r.PollState.RbeInstance,
		BotSession: srv.rbeBotSession("", remoteworkers.BotStatus_INITIALIZING, r.Dimensions, nil),
	})
	if err != nil {
		// Return the exact same gRPC error in a reply. This is fine, we trust the
		// bot, it has already been authorized. It is useful for debugging to see
		// the original RBE errors.
		return nil, err
	}
	logging.Infof(ctx, "Session ID: %s", session.Name)
	if len(session.Leases) != 0 {
		logging.Errorf(ctx, "Unexpected leases when just opening the session: %v", session.Leases)
	}

	// Return the fresh token that wraps the session ID. The bot will use it to
	// update the session.
	sessionToken, expiry, err := srv.genSessionToken(ctx, r.PollState, session.Name)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "could not generate session token")
	}
	return &CreateBotSessionResponse{
		SessionToken:  sessionToken,
		SessionExpiry: expiry.Unix(),
		SessionID:     session.Name,
	}, nil
}

////////////////////////////////////////////////////////////////////////////////
// UpdateBotSession handler.

// Lease is a JSON representation of a relevant subset of remoteworkers.Lease.
type Lease struct {
	// ID is the unique reservation ID. Required.
	ID string `json:"id"`
	// State is a lease state as stringy remoteworkers.LeaseState enum. Required.
	State string `json:"state"`
	// Payload is the reservation payload as it was submitted, as JSONPB Any.
	Payload map[string]interface{} `json:"payload,omitempty"`
	// Result is the execution result for completed leases, as JSONPB Any.
	Result map[string]interface{}
}

// UpdateBotSessionRequest is a body of `/bot/rbe/session/update` request.
//
// If PollToken is present, it will be used to refresh state stored in the
// session token.
type UpdateBotSessionRequest struct {
	// SessionToken is a token returned by the previous call. Required.
	SessionToken []byte `json:"session_token"`
	// PollToken is a token produced by Python server in `/bot/poll`.
	PollToken []byte `json:"poll_token,omitempty"`
	// Dimensions is dimensions reported by the bot. Required.
	Dimensions map[string][]string `json:"dimensions"`
	// The intended bot session status as stringy remoteworkers.BotStatus enum.
	Status string `json:"status"`
	// The lease the bot is currently working on (or just finished working).
	Lease *Lease `json:"lease,omitempty"`
}

func (r *UpdateBotSessionRequest) ExtractPollToken() []byte               { return r.PollToken }
func (r *UpdateBotSessionRequest) ExtractSessionToken() []byte            { return r.SessionToken }
func (r *UpdateBotSessionRequest) ExtractDimensions() map[string][]string { return r.Dimensions }

type UpdateBotSessionResponse struct {
	// SessionToken is a refreshed session token.
	SessionToken []byte `json:"session_token"`
	// SessionExpiry is when the token expires, as Unix timestamp in seconds.
	SessionExpiry int64 `json:"session_expiry"`
	// The lease the bot should be working on or should cancel, if any.
	Lease *Lease `json:"lease,omitempty"`
}

// UpdateBotSession is an RPC handler that updates a bot session.
func (srv *SessionServer) UpdateBotSession(ctx context.Context, body *UpdateBotSessionRequest, r *botsrv.Request) (botsrv.Response, error) {
	// More logs for debugging.
	logging.Infof(ctx, "Status: %s", body.Status)
	if body.Lease != nil {
		logging.Infof(ctx, "Lease ID: %s", body.Lease.ID)
		logging.Infof(ctx, "Lease state: %s", body.Lease.State)
	}

	// This can happen if the session token was omitted.
	if r.SessionID == "" {
		return nil, status.Errorf(codes.InvalidArgument, "missing session ID")
	}
	// Need a recognizable status enum.
	botStatus := remoteworkers.BotStatus(remoteworkers.BotStatus_value[body.Status])
	if botStatus == remoteworkers.BotStatus_BOT_STATUS_UNSPECIFIED {
		return nil, status.Errorf(codes.InvalidArgument, "unrecognized session status %q", body.Status)
	}

	// Convert our Lease to the RBE remoteworkers.Lease.
	var leaseIn *remoteworkers.Lease
	if body.Lease != nil {
		leaseIn = &remoteworkers.Lease{
			Id:    body.Lease.ID,
			State: remoteworkers.LeaseState(remoteworkers.LeaseState_value[body.Lease.State]),
		}
		if leaseIn.State == remoteworkers.LeaseState_LEASE_STATE_UNSPECIFIED {
			return nil, status.Errorf(codes.InvalidArgument, "unrecognized lease state %q", body.Status)
		}
		// Completed leases need to have the status and result populated.
		if leaseIn.State == remoteworkers.LeaseState_COMPLETED {
			if body.Lease.Result == nil {
				return nil, status.Errorf(codes.InvalidArgument, "no result in the completed lease")
			}
			result, err := anypb.New(&internalspb.PollState{}) // TODO
			if err != nil {
				return nil, status.Errorf(codes.Internal, "failed to serialize TaskResult")
			}
			leaseIn.Status = &statuspb.Status{} // OK, lease processed
			leaseIn.Result = result
		}
	}

	// Since we are running on GAE, we can't really block for long waiting for new
	// leases. Note that giving very small deadlines to RBE may cause it not to do
	// anything at all. 40s seems fine though and should give us 20s more seconds
	// to finish processing the request to fit GAE's 20s limit.
	//
	// TODO(vadimsh): This needs more tuning, in particular in combination with
	// GAE's `max_concurrent_requests` parameter.
	started := clock.Now(ctx)
	rpcCtx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	session, err := srv.rbe.UpdateBotSession(rpcCtx, &remoteworkers.UpdateBotSessionRequest{
		Name:       r.SessionID,
		BotSession: srv.rbeBotSession(r.SessionID, botStatus, r.Dimensions, leaseIn),
	})
	logging.Infof(ctx, "UpdateBotSession took %s", clock.Now(ctx).Sub(started))
	if err != nil {
		// Return the exact same gRPC error in a reply. This is fine, we trust the
		// bot, it has already been authorized. It is useful for debugging to see
		// the original RBE errors.
		return nil, err
	}

	// The RBE backend should not be updating the bot status itself. Verify this
	// by logging when/if this happens.
	if session.Status != botStatus {
		logging.Errorf(ctx, "Unexpected status change from RBE: %s => %s", botStatus, session.Status)
	}

	// The RBE backend should never assign more than one lease to the bot (at
	// least in the current implementation). Thus following cases as possible:
	//
	// 1. We reported a lease as ACTIVE, and got the same lease back, perhaps with
	//    new CANCELLED state.
	// 2. We reported a lease as COMPLETED, and got no leases back. It means the
	//    bot should be idle now.
	// 3. We reported a lease as COMPLETED, and got a *new* lease back. The
	//    bot should start working on it right away.
	// 4. We didn't report any leases (i.e. the bot was idle), but got a new
	//    lease. The bot should start working on it right away.
	//
	// Any other states (like getting multiple leases in the response) should not
	// be possible currently. Log errors if they are encountered.
	var leaseOut *Lease
	for _, rbeLease := range session.Leases {
		if leaseOut != nil {
			logging.Errorf(ctx, "Ignoring extra lease %v", rbeLease)
			continue
		}

		// TODO: deserialize the payload, if any.
		//

		// Check if we've got back the exact same lease. Log state changes initiated
		// by RBE (such us canceling the lease).
		if leaseIn != nil && rbeLease.Id == leaseIn.Id {
			if rbeLease.State != leaseIn.State {
				logging.Warningf(ctx, "RBE changed lease state: %v => %v", leaseIn.State, rbeLease.State)
			}
		}
	}

	// Refresh the session token and embed new, potentially updated, PollState
	// into it. Note that generating token is just a local HMAC operation, which
	// is super fast.
	sessionToken, expiry, err := srv.genSessionToken(ctx, r.PollState, r.SessionID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "could not generate session token")
	}
	return &UpdateBotSessionResponse{
		SessionToken:  sessionToken,
		SessionExpiry: expiry.Unix(),
		Lease:         leaseOut,
	}, nil
}

////////////////////////////////////////////////////////////////////////////////
// Commons.

// sessionTokenExpiry puts a limit on how seldom an active bot should call
// Swarming RBE endpoints. Healthy bots will never ever hit this limit, it calls
// an endpoint every few minutes.
const sessionTokenExpiry = 4 * time.Hour

// genSessionToken generates a new session token.
func (srv *SessionServer) genSessionToken(ctx context.Context, ps *internalspb.PollState, rbeSessionID string) (tok []byte, expiry time.Time, err error) {
	expiry = clock.Now(ctx).Add(sessionTokenExpiry).Round(time.Second)

	blob, err := srv.hmacSecret.GenerateToken(&internalspb.BotSession{
		RbeBotSessionId: rbeSessionID,
		PollState:       ps,
		Expiry:          timestamppb.New(expiry),
	})
	if err != nil {
		return nil, time.Time{}, err
	}

	return blob, expiry, nil
}

// rbeBotSession constructs remoteworkers.BotSession based on validated bot
// dimensions and other request parameters.
func (srv *SessionServer) rbeBotSession(sessionID string, status remoteworkers.BotStatus, dims map[string][]string, lease *remoteworkers.Lease) *remoteworkers.BotSession {
	return nil
}
