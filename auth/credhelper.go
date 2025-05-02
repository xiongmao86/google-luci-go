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

package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"go.chromium.org/luci/auth/internal"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/exec"
	"go.chromium.org/luci/common/logging"
)

// CredentialHelperProtocol are supported formats of credential helpers.
type CredentialHelperProtocol string

const (
	// CredentialHelperReclient indicates to use a reclient-compatible helper.
	//
	// A compatible helper expects no stdin and produces stdout that looks like
	// this:
	//
	//  {
	//    "headers": {
	//      "Authorization": "Bearer ya29.A0..."
	//    },
	//    "token":"ya29.A0...",
	//    "expiry": "Thu May  1 15:08:49 PDT 2025"
	//  }
	//
	// The token an expiry will be taken from "token" and "expiry" fields. Both
	// fields are required. "headers" field should either be missing or empty or
	// contain only "Authorization" header containing the same token: any extra
	// headers are not supported currently.
	CredentialHelperReclient CredentialHelperProtocol = "reclient"
)

// CredentialHelperConfig specifies how to run an external credential helper.
type CredentialHelperConfig struct {
	// Protocol defines the flavor of the protocol of the credential helper.
	//
	// This primarily affects how the input is sent and how the output is parsed.
	Protocol CredentialHelperProtocol

	// Path is the path to the credential helper binary.
	//
	// It will be resolved via exec.LookPath(...). Paths containing "." are not
	// allowed.
	Path string

	// Args is an extra command line arguments to pass to the credential helper.
	//
	// Optional.
	Args []string
}

// ParseCredentialHelperSpec constructs CredentialHelperConfig from a string.
func ParseCredentialHelperSpec(spec string) (*CredentialHelperConfig, error) {
	return &CredentialHelperConfig{
		Protocol: CredentialHelperReclient,
		Path:     "/Users/vadimsh/re-client/cmd/credshelper/credshelper",
		Args: []string{
			"-auth_source=automatidcAuth",
		},
	}, nil
}

type credHelperTokenProvider struct {
	cfg     CredentialHelperConfig
	handler func(stdout []byte) (*oauth2.Token, error)
}

// newCredHelperTokenProvider makes an internal.TokenProvider that calls
// the credential helper binary.
func newCredHelperTokenProvider(cfg *CredentialHelperConfig) (internal.TokenProvider, error) {
	path, err := exec.LookPath(cfg.Path)
	if err != nil {
		return nil, errors.Fmt("bad credential helper path %q: %w", path, err)
	}

	var handler func(stdout []byte) (*oauth2.Token, error)
	switch cfg.Protocol {
	case CredentialHelperReclient:
		handler = reclientHandler
	default:
		return nil, errors.Fmt("unrecognized credential helper protocol %q", cfg.Protocol)
	}

	return &credHelperTokenProvider{
		cfg: CredentialHelperConfig{
			Protocol: cfg.Protocol,
			Path:     path,
			Args:     cfg.Args,
		},
		handler: handler,
	}, nil
}

func (p *credHelperTokenProvider) RequiresInteraction() bool {
	return false
}

func (p *credHelperTokenProvider) Lightweight() bool {
	return true // do not use the on-disk cache
}

func (p *credHelperTokenProvider) Email() string {
	// It is hard to get the email in a generic way without doing unnecessary
	// RPCs. Disable this functionality for now until it is really needed. Note
	// that "luci-auth info" still will be able to get the email, since it has
	// a generic fallback path (that does RPCs).
	return internal.NoEmail
}

func (p *credHelperTokenProvider) CacheKey(ctx context.Context) (*internal.CacheKey, error) {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%q\n", p.cfg.Path)
	_, _ = fmt.Fprintf(h, "%v\n", p.cfg.Args)
	return &internal.CacheKey{
		Key: fmt.Sprintf("credhelper/%s/%s", p.cfg.Protocol, hex.EncodeToString(h.Sum(nil))),
	}, nil
}

func (p *credHelperTokenProvider) RefreshToken(ctx context.Context, _, _ *internal.Token) (*internal.Token, error) {
	// Minting and refreshing is the same thing: an invocation of the helper.
	return p.MintToken(ctx, nil)
}

func (p *credHelperTokenProvider) MintToken(ctx context.Context, _ *internal.Token) (*internal.Token, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	var stdout, stderr bytes.Buffer

	args := append([]string{p.cfg.Path}, p.cfg.Args...)
	cmd := exec.CommandContext(ctx, p.cfg.Path, p.cfg.Args...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	logging.Debugf(ctx, "Running the credential helper: %q", args)
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		logCredHelperErr(ctx, "Credential helper call failed", err, &stderr)
		return nil, errors.Fmt("running the credential helper: %w", err)
	}

	tok, err := p.handler(stdout.Bytes())
	if err != nil {
		logCredHelperErr(ctx, "Parsing the credential helper output", err, &stderr)
		return nil, errors.Fmt("parsing the credential helper output: %w", err)
	}

	if clock.Now(ctx).After(tok.Expiry) {
		logCredHelperErr(ctx, "The credential helper is misbehaving", errors.Fmt("the returned token is expired already"), &stderr)
		return nil, errors.Fmt("the credential helper returned expired token")
	}

	return &internal.Token{
		Token:   *tok,
		IDToken: internal.NoIDToken,
		Email:   internal.NoEmail,
	}, nil
}

func logCredHelperErr(ctx context.Context, msg string, err error, stderr *bytes.Buffer) {
	if stderrStr := strings.TrimSpace(stderr.String()); stderrStr != "" {
		logging.Errorf(ctx, "%s: %s:\n%s", msg, err, stderrStr)
	} else {
		logging.Errorf(ctx, "%s: %s", msg, err)
	}
}

////////////////////////////////////////////////////////////////////////////////

// reclientHandler parses reclient-compatible credential helper output.
func reclientHandler(stdout []byte) (*oauth2.Token, error) {
	var out struct {
		Token   string            `json:"token"`
		Headers map[string]string `json:"headers"`
		Expiry  string            `json:"expiry"`
	}
	if err := json.Unmarshal(stdout, &out); err != nil {
		return nil, errors.Fmt("not a valid JSON output format: %w", err)
	}
	switch {
	case out.Token == "":
		return nil, errors.Fmt("no \"token\" field in the output")
	case out.Expiry == "":
		return nil, errors.Fmt("no \"expiry\" field in the output")
	case len(out.Headers) != 0:
		switch auth := out.Headers["Authorization"]; {
		case auth == "":
			return nil, errors.Fmt("no \"Authorization\" header in the output")
		case auth != fmt.Sprintf("Bearer %s", out.Token):
			return nil, errors.Fmt("\"Authorization\" header doesn't match the token")
		case len(out.Headers) > 1:
			return nil, errors.Fmt("the output has extra headers, this is not supported")
		}
	}
	expiry, err := time.Parse(time.UnixDate, out.Expiry)
	if err != nil {
		return nil, errors.Fmt("bad expiry time format %q, must match %q", out.Expiry, time.UnixDate)
	}
	return &oauth2.Token{
		AccessToken: out.Token,
		TokenType:   "Bearer",
		Expiry:      expiry.UTC(),
	}, nil
}
