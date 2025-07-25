// Copyright 2025 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/keys-pub/go-libfido2"
	"go.chromium.org/luci/auth/reauth"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/logging/gologger"
	"go.chromium.org/luci/common/webauthn"
)

// Returns a human readable string of DevciceLocation.
func devLocToString(l *libfido2.DeviceLocation) string {
	return fmt.Sprintf("%v %v (%04x %04x)", l.Manufacturer, l.Product, l.VendorID, l.ProductID)
}

func getDevices(ctx context.Context) ([]*libfido2.Device, error) {
	locs, err := libfido2.DeviceLocations()
	if err != nil {
		return nil, err
	}

	logging.Infof(ctx, "Found %v device locations", len(locs))

	var devs []*libfido2.Device
	for _, loc := range locs {
		dev, err := libfido2.NewDevice(loc.Path)
		if err != nil {
			logging.Errorf(ctx, "Device %v failed to open: %v", devLocToString(loc), err)
			continue
		}
		logging.Infof(ctx, "Device at %v: %v", loc.Path, devLocToString(loc))
		devs = append(devs, dev)
	}

	return devs, nil
}

type fido2AssertionRequest struct {
	rpId          string
	credentialIDs [][]byte
	pin           string
	opts          libfido2.AssertionOpts
	// JSON string of webauthn ClientData
	clientData []byte
	timeout    time.Duration
}

func (r *fido2AssertionRequest) clientDataHash() []byte {
	dgst := sha256.Sum256(r.clientData)
	return dgst[:]
}

func (r *fido2AssertionRequest) FromWebAuthn(req webauthn.GetAssertionRequest) error {
	r.rpId = req.RequestData.RPID

	clientData, err := json.Marshal(webauthn.ClientData{
		Type:        "webauthn.get",
		Challenge:   req.RequestData.Challenge,
		Origin:      fmt.Sprintf(req.Origin),
		CrossOrigin: false,
	})
	if err != nil {
		return errors.WrapIf(err, "failed to create client data")
	}
	r.clientData = clientData

	r.credentialIDs = make([][]byte, len(req.RequestData.AllowCredentials))
	for i, desc := range req.RequestData.AllowCredentials {
		id, err := webauthn.Base64Encoding.DecodeString(desc.ID)
		if err != nil {
			return err
		}
		r.credentialIDs[i] = id
	}

	// Google account's security key registration doesn't set a password.
	r.pin = ""

	// TODO: Fill in opts?
	// Note: Custom handler only fills "appid", prob fine to leave it empty?

	if req.RequestData.TimeoutMillis != 0 {
		r.timeout = time.Duration(req.RequestData.TimeoutMillis) * time.Millisecond
	}

	return nil
}

func toWebAuthnResponseData(
	a libfido2.Assertion,
	clientDataJSON []byte,
) webauthn.GetAssertionResponseData {
	var userHandle []byte
	if a.User.ID != nil {
		userHandle = a.User.ID
	}

	// probably not necessary because this is an optional field?
	clientExtensionResults, err := json.Marshal(map[string]any{
		// No idea what this is, but copying from googlewebauthn plugin response.
		"appid": false,
	})
	if err != nil {
		panic(err)
	}

	return webauthn.GetAssertionResponseData{
		Type: "public-key",
		ID:   webauthn.Base64Encoding.EncodeToString(a.CredentialID),
		Response: webauthn.AuthenticatorAssertionResponse{
			AuthenticatorData: webauthn.Base64Encoding.EncodeToString(a.AuthDataCBOR),
			ClientData:        webauthn.Base64Encoding.EncodeToString(clientDataJSON),
			Signature:         webauthn.Base64Encoding.EncodeToString(a.Sig),
			UserHandle:        webauthn.Base64Encoding.EncodeToString(userHandle),
		},
		// Need to indicate physical SK?
		// TODO: Check spec and determine the right value.
		AuthenticatorAttachemnt: "cross-platform",
		ClientExtensionResults:  clientExtensionResults,
	}
}

func assertWithDevice(
	ctx context.Context,
	d *libfido2.Device,
	r fido2AssertionRequest,
) (*webauthn.GetAssertionResponse, error) {
	assertion, err := d.Assertion(
		r.rpId,
		r.clientDataHash(),
		r.credentialIDs,
		r.pin,
		&r.opts,
	)
	if err != nil {
		logging.Errorf(ctx, "Error: %v", err)
		return nil, err
	}

	// Build WebAuthn response.
	resp := webauthn.GetAssertionResponse{
		Type:         "getResponse",
		ResponseData: toWebAuthnResponseData(*assertion, r.clientData),
	}

	// DEBUG:
	respJson, err := json.Marshal(resp)
	if err != nil {
		return nil, errors.WrapIf(err, "failed to marshal response json")
	}
	logging.Infof(ctx, "WebAuthn response: %v", string(respJson))

	return &resp, nil
}

func main() {
	ctx := gologger.StdConfig.Use(context.Background())
	ctx = logging.SetLevel(ctx, logging.Debug)

	for {
		// Step 1: Read plugin request.
		var wreq webauthn.GetAssertionRequest
		if err := reauth.PluginDecodeStream(os.Stdin, &wreq); err != nil {
			logging.Errorf(ctx, "Failed to decode plugin request: %v", err)
			os.Exit(10)
			return
		}

		// Step 2: Convert to FIDO2 request data.
		var req fido2AssertionRequest
		if err := req.FromWebAuthn(wreq); err != nil {
			logging.Errorf(ctx, "Failed to convert webauthn request to fido2 request: %v", err)
			os.Exit(11)
			return
		}

		// Step 3: Get available FIDO2 devices.
		devs, err := getDevices(ctx)
		if err != nil {
			logging.Errorf(ctx, "Failed to get FIDO2 devices: %v.", err)
			os.Exit(12)
			return
		}

		if len(devs) == 0 {
			logging.Errorf(ctx, "No FIDO2 devices available.")
			os.Exit(13)
			return
		}

		// Step 4: Dispatch request to all available decies.
		logging.Infof(ctx, "Touch your security key to continue.")
		// TODO: Dispatch to all devices.
		resp, err := assertWithDevice(ctx, devs[0], req)
		if err != nil {
			logging.Errorf(ctx, "Failed to complete FIDO2 assertion: %v", err)
			os.Exit(14)
			return
		}

		// Step 5: Write plugin response.
		b, err := reauth.PluginEncode(resp)
		if err != nil {
			logging.Errorf(ctx, "Failed to encode plugin response: %v", b)
			os.Exit(15)
			return
		}
		if _, err := os.Stdout.Write(b); err != nil {
			logging.Errorf(ctx, "Failed to write plugin response: %v", err)
			os.Exit(16)
			return
		}
	}
}
