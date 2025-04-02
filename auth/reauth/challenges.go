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
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"sync"
	"time"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"

	u2fhost "github.com/marshallbrekka/go-u2fhost"
)

// reauthAppID is the canonical AppID for ReAuth.  Reject other values as it may be MITM.
const reauthAppID = "https://www.gstatic.com/securitykey/a/google.com/origins.json"

// u2fEncoding is the encoding used by [u2fhost].
var u2fEncoding = base64.RawURLEncoding

func challengeHandlers(facetID string) map[string]challengeHandler {
	return map[string]challengeHandler{
		"SECURITY_KEY": chainHandler{
			handlers: []challengeHandler{
				customSKHandler{facetID: facetID},
				localSKHandler{facetID: facetID},
			},
		},
	}
}

// A challengeHandler handles a Reauth challenge.
type challengeHandler interface {
	IsAvailable() bool
	Handle(context.Context, challenge) (proposalReply, error)
}

type chainHandler struct {
	handlers []challengeHandler
}

func (h chainHandler) IsAvailable() bool {
	for _, h := range h.handlers {
		if h.IsAvailable() {
			return true
		}
	}
	return false
}

func (h chainHandler) Handle(ctx context.Context, c challenge) (proposalReply, error) {
	for _, h := range h.handlers {
		if !h.IsAvailable() {
			continue
		}
		return h.Handle(ctx, c)
	}
	return proposalReply{}, errors.Reason("chainHandler: no handlers reported available").Err()
}

// A localSKHandler implements local security key challenge.
// Supports U2F USB HID.
type localSKHandler struct {
	facetID string
}

func (localSKHandler) IsAvailable() bool {
	return true
}

func (h localSKHandler) Handle(ctx context.Context, c challenge) (proposalReply, error) {
	logger := logging.Get(ctx)
	logger.Debugf("Starting localSKHandler.Handle")
	defer logger.Debugf("Exiting localSKHandler.Handle")
	logger.Debugf("Reauth localSKHandler.Handle: Got AppId %q", c.SecurityKey.AppID)
	if id := c.SecurityKey.AppID; id != reauthAppID {
		return proposalReply{}, errors.Reason("handle security key challenge: bad AppId %q", id).Err()
	}
	dc := c.SecurityKey.DeviceChallenges
	if len(dc) == 0 {
		return proposalReply{}, errors.Reason("handle security key challenge: no device challenges available").Err()
	}
	reqs := make([]u2fhost.AuthenticateRequest, len(dc))
	for i := range dc {
		reqs[i] = u2fhost.AuthenticateRequest{
			Challenge: u2fEncoding.EncodeToString(dc[i].Challenge),
			Facet:     h.facetID,
			AppId:     c.SecurityKey.AppID,
			KeyHandle: u2fEncoding.EncodeToString(dc[i].KeyHandle),
		}
	}
	d := u2fhost.Devices()
	if len(d) == 0 {
		return proposalReply{}, errors.Reason("handle security key challenge: no devices available").Err()
	}
	var openDevices []u2fhost.Device
	for _, d := range d {
		if err := d.Open(); err != nil {
			logger.Infof("Error opening U2F device: %s", err)
			continue
		}
		defer d.Close()
		openDevices = append(openDevices, d)
	}
	var err error
	for _, req := range reqs {
		var resp *u2fhost.AuthenticateResponse
		resp, err = authWithDevices(ctx, openDevices, &req)
		if err != nil {
			logger.Warningf("Error authenticating U2F device: %s", err)
			continue
		}
		var clientData []byte
		var signatureData []byte
		var keyHandle []byte
		var authenticatorData []byte
		clientData, err = u2fEncoding.DecodeString(resp.ClientData)
		if err != nil {
			logger.Warningf("Error decoding data: %s", err)
			continue
		}
		signatureData, err = u2fEncoding.DecodeString(resp.SignatureData)
		if err != nil {
			logger.Warningf("Error decoding data: %s", err)
			continue
		}
		keyHandle, err = u2fEncoding.DecodeString(resp.KeyHandle)
		if err != nil {
			logger.Warningf("Error decoding data: %s", err)
			continue
		}
		authenticatorData, err = u2fEncoding.DecodeString(resp.AuthenticatorData)
		if err != nil {
			logger.Warningf("Error decoding data: %s", err)
			continue
		}
		return proposalReply{
			SecurityKey: skReply{
				AppID:             req.AppId,
				ClientData:        clientData,
				SignatureData:     signatureData,
				KeyHandle:         keyHandle,
				ReplyType:         "U2F",
				AuthenticatorData: authenticatorData,
			},
		}, nil
	}
	// Use error from last request
	return proposalReply{}, errors.Annotate(err, "localSKHandler.Handle").Err()
}

// authWithDevices attempts to authenticate the request with the given devices.
func authWithDevices(ctx context.Context, d []u2fhost.Device, req *u2fhost.AuthenticateRequest) (*u2fhost.AuthenticateResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	logging.Debugf(ctx, "Attempting device auth with request: %+v", req)
	interval := time.NewTicker(250 * time.Millisecond)
	defer interval.Stop()
	prompt := sync.OnceFunc(func() {
		fmt.Println("\nTouch the flashing U2F device to authenticate.")
	})
	respC := make(chan *u2fhost.AuthenticateResponse, 1)
	errC := make(chan error, len(d))
	var wg sync.WaitGroup
	for _, d := range d {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					errC <- errors.Annotate(ctx.Err(), "U2F device auth").Err()
					return
				case <-interval.C:
					resp, err := d.Authenticate(req)
					if err != nil {
						logging.Debugf(ctx, "Got device authentication error: %s", err)
						if errors.Is(err, &u2fhost.BadKeyHandleError{}) {
							errC <- errors.Annotate(err, "U2F device auth").Err()
							return
						}
						if errors.Is(err, &u2fhost.TestOfUserPresenceRequiredError{}) {
							prompt()
							continue
						}
						logging.Warningf(ctx, "Aborting device auth due to unknown error: %s", err)
						errC <- errors.Annotate(err, "U2F device auth").Err()
						return
					}
					logging.Infof(ctx, "Got successful U2F device response")
					select {
					case respC <- resp:
					default:
						logging.Warningf(ctx, "Successful U2F device response discarded")
					}
					return
				}
			}
		}()
	}
	logging.Debugf(ctx, "Waiting for device auth routines")
	wg.Wait()
	logging.Debugf(ctx, "Finished waiting for device auth routines")
	close(respC)
	close(errC)
	resp, ok := <-respC
	if ok {
		return resp, nil
	}
	var errs errors.MultiError
	for err := range errC {
		errs = append(errs, err)
	}
	return nil, errs.AsError()

}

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
	logging.Debugf(ctx, "Starting customSKHandler.Handle")
	panic("Not implemented yet")
}
