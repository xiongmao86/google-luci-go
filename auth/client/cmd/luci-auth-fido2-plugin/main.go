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
	"sync"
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

	rpID           string
	credentialIDs  [][]byte
	opts           libfido2.AssertionOpts
	clientDataJSON []byte // JSON string of webauthn ClientData
}

func (a *assertOptions) clientDataHash() []byte {
	dgst := sha256.Sum256(a.clientDataJSON)
	return dgst[:]
}

func newAssertOptsFromWebAuthn(req webauthn.GetAssertionRequest) (*assertOptions, error) {
	var a assertOptions
	a.rpID = req.RequestData.RPID

	// See https://www.w3.org/TR/webauthn-2/#dictdef-collectedclientdata for
	// how to fill in this struct.
	clientDataJSON, err := json.Marshal(webauthn.ClientData{
		Type:        "webauthn.get",
		Challenge:   req.RequestData.Challenge,
		Origin:      req.Origin,
		CrossOrigin: false,
	})
	if err != nil {
		return nil, errors.WrapIf(err, "failed to create client data")
	}
	a.clientDataJSON = clientDataJSON

	a.credentialIDs = make([][]byte, len(req.RequestData.AllowCredentials))
	for i, desc := range req.RequestData.AllowCredentials {
		id, err := webauthn.Base64Encoding.DecodeString(desc.ID)
		if err != nil {
			return nil, err
		}
		a.credentialIDs[i] = id
	}

	// We ignore UserActivation field in Webauthn req.RequestData. Here we only
	// require user presence (UP, like a security key touch), because the user
	// should already be logged in with their password.
	//
	// Requiring user verification (UV, like a credential bound FIDO2 PIN) here
	// won't increase security.
	//
	// Note, security keys might still requiring UV regardless of our settings
	// here. Though the keys we tested don't require PIN when user verification
	// is unset.
	a.opts.UV = libfido2.Default
	a.opts.UP = libfido2.True

	if req.RequestData.TimeoutMillis != 0 {
		a.timeout = time.Duration(req.RequestData.TimeoutMillis) * time.Millisecond
	} else {
		// Default time out.
		a.timeout = 30 * time.Second
	}

	// According to WebAuthn specification, WebAuthn extensions are optional.
	// A comformant requester must handle the case where extensions are ignore.
	//
	// For simplicity, we ignore all extensions (don't process them, nor pass
	// them to authenticator).
	//
	// See: https://www.w3.org/TR/webauthn-2/#sctn-extensions

	return &a, nil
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

type assertReply struct {
	*libfido2.Assertion
	error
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

	chReply := make(chan assertReply, 1)
	go func() {
		// PIN shouldn't be necessary, we only require user presence
		// (See assertOptions.FromWebAuthn).
		//
		// We don't have a reliable way to tell if an Assertion requires PIN,
		// so the best we can do is to look check for error code, prompt for
		// PIN, then try again.
		//
		// Note, PIN is only relevant for FIDO2 keys (u2f aren't protected by
		// a PIN).
		pin := ""

		resp, err := dev.Assertion(
			a.rpID,
			a.clientDataHash(),
			a.credentialIDs,
			pin,
			&a.opts,
		)

		if errors.Is(err, libfido2.ErrPinInvalid) || errors.Is(err, libfido2.ErrPinRequired) {
			// TODO(b/433851494): Check for PIN required / wrong PIN, then retry.
			// For now, do nothing and return the error as-is.
		}

		chReply <- assertReply{resp, err}
	}()

	var reply assertReply
	select {
	case <-ctx.Done():
		// Cancel FIDO assertion. If possible, wait for the above goroutine.
		//
		// Note, certain security keys doesn't support cancelling. So the best
		// we can do is to return an error and allowing this program to exit.
		if err := dev.Cancel(); err != nil {
			logging.Errorf(ctx, "Failed to cancel FIDO assertion on device %v: %v", devLocToString(dl), err)
			return nil, ctx.Err()
		} else {
			logging.Infof(ctx, "Waiting for getAssertion to be cancelled on device: %v", devLocToString(dl))
			reply = <-chReply
		}
	case reply = <-chReply:
	}

	return reply.Assertion, reply.error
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
	chReply := make(chan assertReply, len(devLocs))
	defer close(chReply)

	var wg sync.WaitGroup
	defer wg.Wait()

	for _, dl := range devLocs {
		devCtx, cancel := context.WithTimeout(ctx, a.timeout)
		defer cancel()

		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := assertWithDevice(devCtx, dl, a)
			chReply <- assertReply{resp, err}
		}()
	}

	// Blocks until either:
	//   - One success assertion is received.
	//   - All assertions failed.
	var devErrors []error
	for len(devErrors) < len(devLocs) {
		reply := <-chReply
		devErrors = append(devErrors, reply.error)
		if reply.error == nil {
			// Return the first successful assertion.
			return reply.Assertion, nil
		}
	}

	return nil, errors.WrapIf(errors.Join(devErrors...), "all fido assertions failed")
}

func main() {
	ctx := gologger.StdConfig.Use(context.Background())
	ctx = logging.SetLevel(ctx, logging.Debug)

	// Step 1: Read plugin request.
	var wreq webauthn.GetAssertionRequest
	if err := reauth.PluginDecodeStream(os.Stdin, &wreq); err != nil {
		logging.Errorf(ctx, "Failed to decode plugin request: %v", err)
		os.Exit(exitCodeBadPluginRequest)
	}

	// Step 2: Convert to FIDO2 request data.
	assertOpts, err := newAssertOptsFromWebAuthn(wreq)
	if err != nil {
		logging.Errorf(ctx, "Failed to convert webauthn request to fido2 request: %v", err)
		os.Exit(exitCodeBadPluginRequest)
	}

	// Step 3: Get available FIDO2 devices.
	devLocs, err := libfido2.DeviceLocations()
	if err != nil {
		logging.Errorf(ctx, "Failed to list FIDO2 devices: %v.", err)
		os.Exit(exitCodeNoSecurityKey)
	}

	if len(devLocs) == 0 {
		logging.Errorf(ctx, "No FIDO2 devices available.")
		os.Exit(exitCodeNoSecurityKey)
	}

	// Step 4: Dispatch request to all available devices.
	assertion, err := assertWithDevices(ctx, devLocs, *assertOpts)
	if err != nil {
		logging.Errorf(ctx, "Failed to complete FIDO2 assertion: %v", err)
		os.Exit(exitCodeSecurityKeyAssertionError)
	}

	// Step 5: Build WebAuthn response.
	respData, err := toWebAuthnResponseData(*assertion, assertOpts.clientDataJSON)
	if err != nil {
		logging.Errorf(ctx, "failed to convert fido2 assertion to webauthn: %v", err)
		os.Exit(exitCodePluginResponseError)
	}
	webauthnResp := webauthn.GetAssertionResponse{
		Type:         "getResponse",
		ResponseData: *respData,
	}

	// Step 6: Write plugin response.
	if err := reauth.PluginEncodeStream(os.Stdout, webauthnResp); err != nil {
		logging.Errorf(ctx, "Failed to write plugin response: %v", err)
		os.Exit(exitCodePluginResponseError)
	}
}
