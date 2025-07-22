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

package main

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/marshallbrekka/go-u2fhost"
	"go.chromium.org/luci/auth/reauth"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/logging/gologger"
	"go.chromium.org/luci/common/webauthn"
)

func main() {
	ctx := gologger.StdConfig.Use(context.Background())
	if debugLogEnabled() {
		ctx = logging.SetLevel(ctx, logging.Debug)
	}

	if err := run(ctx); err != nil {
		logging.Errorf(ctx, "Error: %s", err)
		response := &webauthn.GetAssertionResponse{
			Error: err.Error(),
		}
		if err := reauth.PluginEncodeStream(os.Stdout, response); err != nil {
			logging.Errorf(ctx, "Error writing error response: %s", err)
			os.Exit(1)
		}
		os.Exit(1)
	}
}

func debugLogEnabled() bool {
	return os.Getenv("LUCI_AUTH_DEBUG") != ""
}

func run(ctx context.Context) error {
	// 1. Decode request from stdin.
	var req webauthn.GetAssertionRequest
	if err := reauth.PluginDecodeStream(os.Stdin, &req); err != nil {
		return errors.Fmt("failed to decode request: %w", err)
	}

	// 2. Prepare U2F requests.
	u2fReqs, err := webAuthnToU2FRequests(&req)
	if err != nil {
		return errors.Fmt("failed to prepare U2F requests: %w", err)
	}

	// 3. Find devices.
	allDevices := u2fhost.Devices()
	if len(allDevices) == 0 {
		return errors.New("no U2F devices found")
	}
	var openDevices []u2fhost.Device
	for _, d := range allDevices {
		if err := d.Open(); err != nil {
			logging.Warningf(ctx, "Error opening U2F device: %s", err)
			continue
		}
		defer d.Close()
		openDevices = append(openDevices, d)
	}
	if len(openDevices) == 0 {
		return errors.New("no usable U2F devices found")
	}

	// 4. Authenticate.
	var u2fResp *u2fhost.AuthenticateResponse
	for _, u2fReq := range u2fReqs {
		u2fResp, err = authWithDevices(ctx, openDevices, &u2fReq)
		if err == nil {
			break
		}
		logging.Warningf(ctx, "Authentication with key handle %s failed: %s", u2fReq.KeyHandle, err)
	}
	if u2fResp == nil {
		return errors.Fmt("all authentication attempts failed: %w", err)
	}

	// 5. Construct response.
	response, err := u2fToWebAuthnResponse(u2fResp)
	if err != nil {
		return errors.Fmt("failed to construct response: %w", err)
	}

	// 6. Encode and write response to stdout.
	if err := reauth.PluginEncodeStream(os.Stdout, response); err != nil {
		return errors.Fmt("failed to write response: %w", err)
	}

	return nil
}

func webAuthnToU2FRequests(req *webauthn.GetAssertionRequest) ([]u2fhost.AuthenticateRequest, error) {
	appIDAny, ok := req.RequestData.Extensions["appid"]
	if !ok {
		return nil, errors.New("missing appid in extensions")
	}
	appID, ok := appIDAny.(string)
	if !ok {
		return nil, errors.New("appid is not a string")
	}

	u2fReqs := make([]u2fhost.AuthenticateRequest, len(req.RequestData.AllowCredentials))
	for i, cred := range req.RequestData.AllowCredentials {
		u2fReqs[i] = u2fhost.AuthenticateRequest{
			Challenge: req.RequestData.Challenge,
			Facet:     req.Origin,
			AppId:     appID,
			KeyHandle: cred.ID,
		}
	}
	return u2fReqs, nil
}

func u2fToWebAuthnResponse(u2fResp *u2fhost.AuthenticateResponse) (*webauthn.GetAssertionResponse, error) {
	clientData, err := reauth.ReAuthFromPluginBase64(u2fResp.ClientData)
	if err != nil {
		return nil, errors.Fmt("failed to transcode client data: %w", err)
	}
	authenticatorData, err := reauth.ReAuthFromPluginBase64(u2fResp.AuthenticatorData)
	if err != nil {
		return nil, errors.Fmt("failed to transcode authenticator data: %w", err)
	}
	signature, err := reauth.ReAuthFromPluginBase64(u2fResp.SignatureData)
	if err != nil {
		return nil, errors.Fmt("failed to transcode signature data: %w", err)
	}
	keyHandle, err := reauth.ReAuthFromPluginBase64(u2fResp.KeyHandle)
	if err != nil {
		return nil, errors.Fmt("failed to transcode key handle: %w", err)
	}

	return &webauthn.GetAssertionResponse{
		Type: "getResponse",
		ResponseData: webauthn.GetAssertionResponseData{
			Type: "public-key",
			ID:   keyHandle,
			Response: webauthn.AuthenticatorAssertionResponse{
				ClientData:        clientData,
				AuthenticatorData: authenticatorData,
				Signature:         signature,
			},
		},
	}, nil
}



// authWithDevices attempts to authenticate the request with the given devices.
func authWithDevices(ctx context.Context, d []u2fhost.Device, req *u2fhost.AuthenticateRequest) (*u2fhost.AuthenticateResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	logging.Debugf(ctx, "Attempting device auth with request: %+v", req)
	interval := time.NewTicker(250 * time.Millisecond)
	defer interval.Stop()
	prompt := sync.OnceFunc(func() {
		fmt.Fprintln(os.Stderr, "\nTouch the flashing U2F device to authenticate.")
	})
	respC := make(chan *u2fhost.AuthenticateResponse, 1)
	errC := make(chan error, len(d))
	var wg sync.WaitGroup
	for _, dev := range d {
		wg.Add(1)
		go func(d u2fhost.Device) {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					errC <- errors.Fmt("U2F device auth: %s", ctx.Err())
					return
				case <-interval.C:
					resp, err := d.Authenticate(req)
					if err != nil {
						logging.Debugf(ctx, "Got device authentication error: %s", err)
						if errors.Is(err, &u2fhost.BadKeyHandleError{}) {
							errC <- errors.Fmt("U2F device auth: %s", err)
							return
						}
						if errors.Is(err, &u2fhost.TestOfUserPresenceRequiredError{}) {
							prompt()
							continue
						}
						logging.Warningf(ctx, "Aborting device auth due to unknown error: %s", err)
						errC <- errors.Fmt("U2F device auth: %s", err)
						return
					}
					logging.Debugf(ctx, "Got successful U2F device response")
					select {
					case respC <- resp:
					default:
						logging.Warningf(ctx, "Successful U2F device response discarded")
					}
					return
				}
			}
		}(dev)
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
