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

	"github.com/fxamacker/cbor/v2"
	"github.com/keys-pub/go-libfido2"
	"go.chromium.org/luci/auth/reauth"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/logging/gologger"
	"go.chromium.org/luci/common/webauthn"
)

// We use distinct exit codes to indicate failures.
const (
	// POSIX convention.
	exitCodeGeneralError = 1
	exitCodeBadUsage     = 2

	// Input (os.Stdin) to this plugin can't be processed, such as invalid
	// format.
	exitCodeBadPluginRequest = 10

	// No usable security key found.
	exitCodeNoSecurityKey = 11

	// Failed to complete security key challenge, such as timeout.
	exitCodeSecurityKeyAssertionError = 12

	// Failed to write plugin response. For example, if we can't handle the
	// the data returned by FIDO2 library.
	exitCodePluginResponseError = 13
)

// Returns a human readable string of DevciceLocation.
func devLocToString(l *libfido2.DeviceLocation) string {
	return fmt.Sprintf("%v %v (%04x %04x)", l.Manufacturer, l.Product, l.VendorID, l.ProductID)
}

// Helper struct to wrap information necessary for calling assertWithDevices.
type assertOptions struct {
	timeout time.Duration

	rpId          string
	credentialIDs [][]byte
	pin           string
	opts          libfido2.AssertionOpts
	clientData    []byte // JSON string of webauthn ClientData
}

func (a *assertOptions) clientDataHash() []byte {
	dgst := sha256.Sum256(a.clientData)
	return dgst[:]
}

func (a *assertOptions) FromWebAuthn(req webauthn.GetAssertionRequest) error {
	a.rpId = req.RequestData.RPID

	// See https://www.w3.org/TR/webauthn-2/#dictdef-collectedclientdata for
	// how to fill in this struct.
	clientData, err := json.Marshal(webauthn.ClientData{
		Type:        "webauthn.get",
		Challenge:   req.RequestData.Challenge,
		Origin:      req.Origin,
		CrossOrigin: false,
	})
	if err != nil {
		return errors.WrapIf(err, "failed to create client data")
	}
	a.clientData = clientData

	a.credentialIDs = make([][]byte, len(req.RequestData.AllowCredentials))
	for i, desc := range req.RequestData.AllowCredentials {
		id, err := webauthn.Base64Encoding.DecodeString(desc.ID)
		if err != nil {
			return err
		}
		a.credentialIDs[i] = id
	}

	// We only requrie user presence (UP, like a security key touch), because the
	// user should already be logged in with their password.
	//
	// Requiring user verification (UV, like the PIN set on a FIDO2 security key)
	// here won't increase security.
	//
	// Note, certain security key brands might requiring UV regardless of our
	// settings here. Though the keys we tested don't require PIN when user
	// verification is unset.
	a.opts.UV = libfido2.Default
	a.opts.UP = libfido2.True

	// PIN shouldn't be necessary for UP=1, UV=0 (see comments above).
	// Ideally, we would implement logic to check if PINs are necessary and show a
	// PIN input dialog.
	//
	// Note, PIN is only relevant for FIDO2 keys (u2)
	a.pin = ""

	if req.RequestData.TimeoutMillis != 0 {
		a.timeout = time.Duration(req.RequestData.TimeoutMillis) * time.Millisecond
	} else {
		// Default time out.
		a.timeout = 30 * time.Second
	}

	// According to WebAuthn specification, WebAuthn extensions are optional.
	// A comformant requestor must handle the case where extensions are ignore.
	//
	// For simplicity, we ignore all extensions (don't process them, nor pass
	// them to authenticator).
	//
	// See: https://www.w3.org/TR/webauthn-2/#sctn-extensions

	return nil
}

// Convert a CBOR encoded byte string to []byte.
func cborToBytes(authDataCBOR []byte) ([]byte, error) {
	var authDataRaw []byte
	if err := cbor.Unmarshal(authDataCBOR, &authDataRaw); err != nil {
		return nil, err
	}
	return authDataRaw, nil
}

func toWebAuthnResponseData(
	a libfido2.Assertion,
	clientDataJSON []byte,
) (*webauthn.GetAssertionResponseData, error) {
	// Per FIDO2 spec, AuthData is a byte string.
	// See: https://www.w3.org/TR/webauthn-2/#sctn-authenticator-data
	//
	// go-libfido2 wraps it in CBOR encoding, so we need to convert it to raw
	// a byte array.
	authData, err := cborToBytes(a.AuthDataCBOR)
	if err != nil {
		return nil, err
	}

	return &webauthn.GetAssertionResponseData{
		Type: "public-key",
		ID:   webauthn.Base64Encoding.EncodeToString(a.CredentialID),
		Response: webauthn.AuthenticatorAssertionResponse{
			AuthenticatorData: webauthn.Base64Encoding.EncodeToString(authData),
			ClientData:        webauthn.Base64Encoding.EncodeToString(clientDataJSON),
			Signature:         webauthn.Base64Encoding.EncodeToString(a.Sig),
		},
		AuthenticatorAttachemnt: "cross-platform",
	}, nil
}

// Calls FIDO2 API to assert in a goroutine.
//
// Returns when assertion is performed or when ctx is cancelled.
func assertWithDevice(
	ctx context.Context,
	dl *libfido2.DeviceLocation,
	a assertOptions,
) (*libfido2.Assertion, error) {
	dev, err := libfido2.NewDevice(dl.Path)
	if err != nil {
		return nil, errors.WrapIf(err, fmt.Sprintf("failed to open fido2 device at %v", devLocToString(dl)))
	}

	logging.Infof(ctx, "requesting assertion on %v %v", dl, devLocToString(dl))

	chResp := make(chan *libfido2.Assertion, 1)
	defer close(chResp)
	chErr := make(chan error, 1)
	defer close(chErr)

	go func() {
		resp, err := dev.Assertion(
			a.rpId,
			a.clientDataHash(),
			a.credentialIDs,
			a.pin,
			&a.opts,
		)
		if err != nil {
			chErr <- err
		} else {
			chResp <- resp
		}
	}()

	select {
	case <-ctx.Done():
		// Cancel operation on FIDO2 decvice if context is cancelled.
		dev.Cancel()
		return nil, ctx.Err()
	case resp := <-chResp:
		return resp, nil
	case err := <-chErr:
		return nil, err
	}
}

// assertWithDevices issues FIDO2 assertion request to all devices in `devLocs`.
//
// It returns the first success response, or an error if all device assertions
// fail (or timed-out).
func assertWithDevices(
	ctx context.Context,
	devLocs []*libfido2.DeviceLocation,
	a assertOptions,
) (*libfido2.Assertion, error) {
	chResp := make(chan *libfido2.Assertion, len(devLocs))
	defer close(chResp)
	chErr := make(chan error, len(devLocs))
	defer close(chErr)

	devCtx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()

	for _, dl := range devLocs {
		go func() {
			resp, err := assertWithDevice(devCtx, dl, a)
			if err == nil {
				chResp <- resp
			}

			// Always write error channel to signal completion.
			chErr <- err
		}()
	}

	// Blocks until either:
	//   - One success assertion is received.
	//   - All assertion failed: chErr receives exactly len(dl) values
	var devErrors []error
	var outResp *libfido2.Assertion
	for len(devErrors) < len(devLocs) {
		select {
		case resp := <-chResp:
			// Record the first successful response, then cancel other assertion requests.
			outResp = resp
			cancel()
		case err := <-chErr:
			devErrors = append(devErrors, err)
		}
	}

	if outResp != nil {
		return outResp, nil
	} else {
		return nil, errors.WrapIf(errors.Join(devErrors...), "all fido assertions failed")
	}
}

func main() {
	ctx := gologger.StdConfig.Use(context.Background())
	ctx = logging.SetLevel(ctx, logging.Debug)

	// Step 1: Read plugin request.
	var wreq webauthn.GetAssertionRequest
	if err := reauth.PluginDecodeStream(os.Stdin, &wreq); err != nil {
		logging.Errorf(ctx, "Failed to decode plugin request: %v", err)
		os.Exit(exitCodeBadPluginRequest)
		return
	}

	// Step 2: Convert to FIDO2 request data.
	var req assertOptions
	if err := req.FromWebAuthn(wreq); err != nil {
		logging.Errorf(ctx, "Failed to convert webauthn request to fido2 request: %v", err)
		os.Exit(exitCodeBadPluginRequest)
		return
	}

	// Step 3: Get available FIDO2 devices.
	devLocs, err := libfido2.DeviceLocations()
	if err != nil {
		logging.Errorf(ctx, "Failed to list FIDO2 devices: %v.", err)
		os.Exit(exitCodeNoSecurityKey)
		return
	}

	if len(devLocs) == 0 {
		logging.Errorf(ctx, "No FIDO2 devices available.")
		os.Exit(exitCodeNoSecurityKey)
		return
	}

	// Step 4: Dispatch request to all available decies.
	assertion, err := assertWithDevices(ctx, devLocs, req)
	if err != nil {
		logging.Errorf(ctx, "Failed to complete FIDO2 assertion: %v", err)
		os.Exit(exitCodeSecurityKeyAssertionError)
		return
	}

	// Step 5: Build WebAuthn response.
	respData, err := toWebAuthnResponseData(*assertion, req.clientData)
	if err != nil {
		logging.Errorf(ctx, "failed to convert fido2 assertion to webauthn: %v", err)
		os.Exit(exitCodePluginResponseError)
	}

	// Step 6: Write plugin response.
	b, err := reauth.PluginEncode(webauthn.GetAssertionResponse{
		Type:         "getResponse",
		ResponseData: *respData,
	})
	if err != nil {
		logging.Errorf(ctx, "Failed to encode plugin response: %v", b)
		os.Exit(exitCodePluginResponseError)
		return
	}
	if _, err := os.Stdout.Write(b); err != nil {
		logging.Errorf(ctx, "Failed to write plugin response: %v", err)
		os.Exit(exitCodePluginResponseError)
		return
	}
}
