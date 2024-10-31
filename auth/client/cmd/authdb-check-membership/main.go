// Copyright 2020 The LUCI Authors.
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
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"go.chromium.org/luci/auth"
	"go.chromium.org/luci/auth/client/authcli"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/logging/gologger"
	"go.chromium.org/luci/hardcoded/chromeinfra"
)

var (
	authServiceURL = flag.String(
		"auth-service-url",
		"http://localhost:8800",
		"URL of an Auth Service to send queries")
)

type responseJSON struct {
	IsMember bool `json:"is_member"`
}

func main() {
	ctx := context.Background()
	ctx = gologger.StdConfig.Use(ctx)
	if err := run(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	authFlags := authcli.Flags{}
	authFlags.Register(flag.CommandLine, chromeinfra.DefaultAuthOptions())

	flag.Parse()

	opts, err := authFlags.Options()
	if err != nil {
		return err
	}
	authenticator := auth.NewAuthenticator(ctx, auth.SilentLogin, opts)
	client, err := authenticator.Client()
	if err != nil {
		return err
	}

	resp, err := call(ctx, client, *authServiceURL)
	if err != nil {
		return err
	}

	pretty, err := json.MarshalIndent(resp, "", "  ")
	if err != nil {
		return err
	}

	fmt.Printf("%s", pretty)
	return nil
}

func call(ctx context.Context, client *http.Client, authServiceURL string) (*responseJSON, error) {
	url := strings.Join([]string{
		authServiceURL,
		"auth/api/v1/memberships/check?identity=user%3Aaredulla%40google.com&groups=mdb%2Fchrome-troopers",
	}, "/")
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, errors.Annotate(err, "failed to prepare the request").Err()
	}

	// Grab JSON response.
	logging.Infof(ctx, "Sending GET request to %s...", url)
	resp, err := client.Do(req.WithContext(ctx))
	if err != nil {
		return nil, errors.Annotate(err, "failed to send the request to the Auth Service").Err()
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return nil, errors.Annotate(err, "failed to read the response from the Auth Service").Err()
	}
	if resp.StatusCode != 200 {
		return nil, errors.Reason("unexpected response with code %d from the Auth Service: %s", resp.StatusCode, body).Err()
	}

	out := &responseJSON{}
	if err := json.Unmarshal(body, out); err != nil {
		return nil, errors.Annotate(err, "failed to JSON unmarshal the response").Err()
	}

	return out, nil
}
