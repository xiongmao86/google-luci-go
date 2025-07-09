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
	"encoding/base64"
	"fmt"
	"sync"
	"time"

	"github.com/marshallbrekka/go-u2fhost"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
)

// A localSKHandler implements local security key challenge.
// Supports U2F USB HID.
type localSKHandler struct {
	facetID string
}

func (localSKHandler) IsAvailable() bool {
	return true
}

func (h localSKHandler) Handle(ctx context.Context, c challenge) (*proposalReply, error) {
	logging.Debugf(ctx, "Starting localSKHandler.Handle")
	defer logging.Debugf(ctx, "Exiting localSKHandler.Handle")
	logging.Debugf(ctx, "Reauth localSKHandler.Handle: Got AppId %q", c.SecurityKey.AppID)
	dc := c.SecurityKey.DeviceChallenges
	if len(dc) == 0 {
		return nil, errors.New("handle security key challenge: no device challenges available")
	}
	reqs := make([]u2fhost.AuthenticateRequest, len(dc))
	for i := range dc {
		challenge, err := u2fFromReAuth(dc[i].Challenge)
		if err != nil {
			return nil, errors.Fmt("handle security key challenge: encode challenge for device %d: %s", i, err)
		}
		keyHandle, err := u2fFromReAuth(dc[i].KeyHandle)
		if err != nil {
			return nil, errors.Fmt("handle security key challenge: encode key handle for device %d: %s", i, err)
		}
		reqs[i] = u2fhost.AuthenticateRequest{
			Challenge: challenge,
			Facet:     h.facetID,
			AppId:     c.SecurityKey.AppID,
			KeyHandle: keyHandle,
		}
	}
	d := u2fhost.Devices()
	if len(d) == 0 {
		return nil, errors.New("handle security key challenge: no devices available")
	}
	var openDevices []u2fhost.Device
	for _, d := range d {
		if err := d.Open(); err != nil {
			logging.Infof(ctx, "Error opening U2F device: %s", err)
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
			logging.Warningf(ctx, "Error authenticating U2F device: %s", err)
			continue
		}

		clientData, err := reAuthFromU2F(resp.ClientData)
		if err != nil {
			return nil, errors.Fmt("handle security key challenge: encode client data: %s", err)
		}
		signatureData, err := reAuthFromU2F(resp.SignatureData)
		if err != nil {
			return nil, errors.Fmt("handle security key challenge: encode signature data: %s", err)
		}
		keyHandle, err := reAuthFromU2F(resp.KeyHandle)
		if err != nil {
			return nil, errors.Fmt("handle security key challenge: encode key handle: %s", err)
		}
		authenticatorData, err := reAuthFromU2F(resp.AuthenticatorData)
		if err != nil {
			return nil, errors.Fmt("handle security key challenge: encode authenticator data: %s", err)
		}

		return &proposalReply{
			SecurityKey: skReply{
				AppID:             req.AppId,
				ClientData:        clientData,
				SignatureData:     signatureData,
				KeyHandle:         keyHandle,
				ReplyType:         skU2F,
				AuthenticatorData: authenticatorData,
			},
		}, nil
	}
	// Use error from last request
	return nil, errors.Fmt("localSKHandler.Handle: %s", err)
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

// u2fEncoding is the encoding used by [u2fhost].
var u2fEncoding = base64.RawURLEncoding

// u2fFromReAuth converts ReAuth base64 to [u2fhost].
func u2fFromReAuth(s string) (string, error) {
	s2, err := transcodeBasee64(reauthEncoding, u2fEncoding, s)
	if err != nil {
		return "", errors.Fmt("u2fFromReAuth: %s", err)
	}
	return s2, nil
}

// reAuthFromU2f converts a [u2fhost] base64 string to ReAuth.
func reAuthFromU2F(s string) (string, error) {
	s2, err := transcodeBasee64(u2fEncoding, reauthEncoding, s)
	if err != nil {
		return "", errors.Fmt("reAuthFromU2F: %s", err)
	}
	return s2, nil
}

type base64Encoding interface {
	DecodeString(string) ([]byte, error)
	EncodeToString([]byte) string
}

func transcodeBasee64(from, to base64Encoding, s string) (string, error) {
	d, err := from.DecodeString(s)
	if err != nil {
		return "", err
	}
	return to.EncodeToString(d), nil
}
