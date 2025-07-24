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

	"github.com/keys-pub/go-libfido2"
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
	rpId           string
	clientDataHash [32]byte
	credentialIDs  [][]byte
	pin            string
	opts           libfido2.AssertionOpts

	// ClientData to reply in GetAssertionResponse.
	ClientData webauthn.ClientData
}

func (r *fido2AssertionRequest) FromWebAuthn(req webauthn.GetAssertionRequest) error {
	r.rpId = req.RequestData.RPID

	clientData, err := json.Marshal(webauthn.ClientData{
		Type:      "webauthn.get",
		Challenge: req.RequestData.Challenge,
		// Origin is typically derived from the relying party ID.
		Origin: fmt.Sprintf(req.Origin),
	})
	if err != nil {
		return errors.WrapIf(err, "failed to create client data")
	}

	r.clientDataHash = sha256.Sum256(clientData)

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

	// TODO: Fill in opts.
	// Note: Custom handler only fills "appid", prob fine to leave it empty?

	return nil
}

func assertWithDevice(ctx context.Context, d *libfido2.Device, r fido2AssertionRequest) (*libfido2.Assertion, error) {
	assertion, err := d.Assertion(
		r.rpId,
		r.clientDataHash[:],
		r.credentialIDs,
		r.pin,
		&r.opts,
	)
	if err != nil {
		logging.Errorf(ctx, "Error: %v", err)
		return nil, err
	}
	logging.Infof(ctx, "Assertion: %v ", assertion)
	return assertion, nil
}

func main() {
	ctx := gologger.StdConfig.Use(context.Background())
	ctx = logging.SetLevel(ctx, logging.Debug)

	var testReq webauthn.GetAssertionRequest
	err := json.Unmarshal(
		[]byte(`{"type":"get","origin":"https://accounts.google.com","requestData":{"rpId":"google.com","challenge":"AP2JV8eA4z0kxzcAJgQPkVF_D2UfKesvfqJytmMGxySEc8kz_t-KhrSK1MI_PXxVnqfSDoXqNfIShG19KEOV2N_w3V83WURMLN8-FddAkFAJT0do2ONtPvPsbbfjDQ8DJhRREe5wzFLDm0iS8yXyKBDHsBUcspR3njzoawiBkPte4tVn2eNQEno6g0WsLyCaivK359B58kEqPui64cSfATMyA_uw5xtwViUuuRTb01-mVDVnFdKeD5x4f7j7xCb2v0tKr5bHsMavAMO3gra4XFPCiUjWR6DqkQlJL5c6f2We1unQ8SzT9diFmfS54m-csQfFGfuaTNZp6N0vOci8YWOz5uuZDQa4qbkRrXI2lDU4lKcdYhmaY89mDqmrg1LGQaDqcDYyGJrUsaElDlJiikXX8ah2fk961nSoQjkVqdDwSFHObFu8-n937Y7wLQDu6mByjA3bnrTHSiw1ss7ugjJa6mo3TiTyYH5t1mPRJlA_lD4shNNU6jM44mcpOON4KRS2bN3kBpZcvwcrhSEZ_55NSaVh50wsyTY89BEIfRh9T8ev7r-ruT0qSYPpgT7s-3eIF3rM1rAoDywvrvqDtYNM7UrTeoQnBRc8axKGzmMoQJqPHcdgJ8OdcXwekGYcHyGN-DUcuTDawLy5uxq2zkmSWlvrE7alMZtXEDXBIoDwY4Ws5dvam2CXExKAkQmtIQvY_3G2mpLqDn1ucvVHI3TdDMzwzQhwTpuMYCo1Hw-urIHFQ15BfueD6XvkLL3WUTAgxNQYDmh2CohJ-LyxSqxS2zaKryJFPN_JvVZXHGDpywNawLdNP6hVFWjwhcqrZAgvghpZ75ayWfBVqIHcFs5U3nX06ewKMHjahYXoX12nUbQIF5UEH6rsJNMjSQ499EfOeHKg_OJwUZQ_6ZvpjWTZixpkeI3LyeAHh1Qbd7mwF92l3A","timeout":30000,"allowCredentials":[{"type":"public-key","id":"qsvxKGUeynDsUJh0QRhdOjN83dWBzvxICoHOZUyhrZQpnLr5XGlAJHCOWRTMwl3Lva1Qh_msB94PDYswdZHx8g"}],"userVerification":"required","extensions":{"appid":"google.com"}}}`),
		&testReq,
	)
	if err != nil {
		panic(err)
	}

	var req fido2AssertionRequest
	if err := req.FromWebAuthn(testReq); err != nil {
		logging.Errorf(ctx, "Failed to convert webauthn request to fido2 request: %v", err)
	}

	devs, err := getDevices(ctx)
	if err != nil {
		logging.Errorf(ctx, "Failed to get FIDO2 devices: %v.", err)
		return
	}

	if len(devs) == 0 {
		logging.Errorf(ctx, "No FIDO2 devices available.")
		os.Exit(2)
		return
	}

	// TODO: dispatch request to all devices.
	logging.Infof(ctx, "Touch your security key to continue.")
	assertWithDevice(ctx, devs[0], req)
}
