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
	"fmt"
	"os"
	"sync"
	"time"

	u2fhost "github.com/marshallbrekka/go-u2fhost"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
)

func challengeHandlers(facetID string) map[string]challengeHandler {
	return map[string]challengeHandler{
		"SECURITY_KEY": chainHandler{
			handlers: []challengeHandler{
				localSKHandler{facetID: facetID},
			},
		},
	}
}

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

type localSKHandler struct {
	facetID string
}

func (localSKHandler) IsAvailable() bool {
	return true
}

func (h localSKHandler) Handle(ctx context.Context, c challenge) (proposalReply, error) {
	logging.Debugf(ctx, "Starting localSKHandler.Handle")
	dc := c.SecurityKey.DeviceChallenges
	if len(dc) == 0 {
		return proposalReply{}, errors.Reason("handle security key challenge: no device challenges available").Err()
	}
	reqs := make([]u2fhost.AuthenticateRequest, len(dc))
	for i := range dc {
		reqs[i] = u2fhost.AuthenticateRequest{
			Challenge: string(dc[i].Challenge),
			Facet:     h.facetID,
			AppId:     c.SecurityKey.AppID,
			KeyHandle: string(dc[i].KeyHandle),
		}
	}
	// XXXXXXXXXXXXXX check app id
	d := u2fhost.Devices()
	if len(d) == 0 {
		return proposalReply{}, errors.Reason("handle security key challenge: no devices available").Err()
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
		} else {
			return proposalReply{
				Credential: "",
				SecurityKey: skReply{
					AppID:             req.AppId,
					ClientData:        []byte(resp.ClientData), // XXXXXXXXXXXX maybe JSON encode
					SignatureData:     []byte(resp.SignatureData),
					KeyHandle:         []byte(resp.KeyHandle),
					ReplyType:         "U2F",
					AuthenticatorData: []byte(resp.AuthenticatorData),
				},
			}, nil
		}
	}
	// Use error from last request
	return proposalReply{}, errors.Annotate(err, "localSKHandler.Handle").Err()
}

// authWithDevices attempts to authenticate the request with the given devices.
func authWithDevices(ctx context.Context, d []u2fhost.Device, req *u2fhost.AuthenticateRequest) (*u2fhost.AuthenticateResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	interval := time.NewTicker(250 * time.Millisecond)
	defer interval.Stop()
	prompt := sync.OnceFunc(func() {
		fmt.Println("\nTouch the flashing U2F device to authenticate.\n")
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
						if _, ok := err.(u2fhost.TestOfUserPresenceRequiredError); ok {
							prompt()
							continue
						}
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
	wg.Wait()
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
	cmd := h.pluginCmd()
	panic("XXXXXXXXXXXXXX")
}
