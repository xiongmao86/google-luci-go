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

// CredentialHelperProtocol is an enum with supported credential helper
// protocols.
type CredentialHelperProtocol string

const (
	// CredentialHelperReclient indicates to use a reclient-compatible helper.
	//
	// A reclient-compatible compatible helper expects no stdin and produces
	// stdout that looks like this:
	//
	//  {
	//    "headers": {
	//      "Authorization": "Bearer ya29.A0..."
	//    },
	//    "token":"ya29.A0...",
	//    "expiry": "Thu May  1 15:08:49 PDT 2025"
	//  }
	//
	// The token and the expiry will be taken from "token" and "expiry" fields.
	// Both these fields are required. "headers" field should either be missing or
	// empty or contain only "Authorization" header containing the same token: any
	// extra headers are treated as an error.
	CredentialHelperReclient CredentialHelperProtocol = "reclient"
)

// CredentialHelper specifies how to run an external credential helper.
type CredentialHelper struct {
	// Protocol defines the flavor of the protocol of the credential helper.
	//
	// This affects how the input is sent and how the output is parsed.
	Protocol CredentialHelperProtocol

	// Executable is the path to the credential helper executable binary.
	//
	// It will be resolved via exec.LookPath(...). Paths containing "." are not
	// allowed.
	Executable string

	// Args are extra command line arguments to pass to the credential helper.
	//
	// Optional.
	Args []string
}

// ParseCredentialHelperSpec constructs CredentialHelper from a string.
//
// The format of the spec is: "protocol=<value> exec=<binary> [<arg>]*" where
// each value either doesn't have spaces, or (if it needs spaces) it is quoted
// with `"` (where `"` inside are escaped as `\"` and `\` itself is escaped as
// `\\`).
//
// For example, this is a valid spec:
//
//	protocol=reclient exec=/usr/bin/credhelper --flag "values with spaces"
//
// Note that if the spec itself is specified in a command line in a shell, `"`
// in it (and other special symbols) must be themselves properly escaped
// according to this shell rules.
func ParseCredentialHelperSpec(spec string) (*CredentialHelper, error) {
	return nil, fmt.Errorf("not implemented yet")
}

type credHelperTokenProvider struct {
	cfg     CredentialHelper
	handler func(stdout []byte) (*oauth2.Token, error)
}

// newCredHelperTokenProvider makes an internal.TokenProvider that calls
// the credential helper binary.
func newCredHelperTokenProvider(cfg *CredentialHelper) (internal.TokenProvider, error) {
	exe, err := exec.LookPath(cfg.Executable)
	if err != nil {
		return nil, errors.Fmt("bad credential helper path %q: %w", cfg.Executable, err)
	}

	var handler func(stdout []byte) (*oauth2.Token, error)
	switch cfg.Protocol {
	case CredentialHelperReclient:
		handler = reclientHandler
	default:
		return nil, errors.Fmt("unrecognized credential helper protocol %q", cfg.Protocol)
	}

	return &credHelperTokenProvider{
		cfg: CredentialHelper{
			Protocol:   cfg.Protocol,
			Executable: exe,
			Args:       cfg.Args,
		},
		handler: handler,
	}, nil
}

// RequiresInteraction implements internal.TokenProvider.
func (p *credHelperTokenProvider) RequiresInteraction() bool {
	return false
}

// RequiresWarmup implements internal.TokenProvider.
func (p *credHelperTokenProvider) RequiresWarmup() bool {
	return true
}

// MemoryCacheOnly implements internal.TokenProvider.
func (p *credHelperTokenProvider) MemoryCacheOnly() bool {
	return true
}

// Email implements internal.TokenProvider.
func (p *credHelperTokenProvider) Email() string {
	// It is hard to get the email in a generic way without doing unnecessary
	// RPCs. Disable this functionality for now until it is really needed. Note
	// that "luci-auth info" still will be able to get the email, since it has
	// a generic fallback path (that does RPCs).
	return internal.NoEmail
}

// CacheKey implements internal.TokenProvider.
func (p *credHelperTokenProvider) CacheKey(ctx context.Context) (*internal.CacheKey, error) {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%q\n", p.cfg.Executable)
	_, _ = fmt.Fprintf(h, "%v\n", p.cfg.Args)
	return &internal.CacheKey{
		Key: fmt.Sprintf("credhelper/%s/%s", p.cfg.Protocol, hex.EncodeToString(h.Sum(nil))),
	}, nil
}

// RefreshToken implements internal.TokenProvider.
func (p *credHelperTokenProvider) RefreshToken(ctx context.Context, _, _ *internal.Token) (*internal.Token, error) {
	// Minting and refreshing is the same thing: an invocation of the helper.
	return p.MintToken(ctx, nil)
}

// MintToken implements internal.TokenProvider.
func (p *credHelperTokenProvider) MintToken(ctx context.Context, _ *internal.Token) (*internal.Token, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var stdout, stderr bytes.Buffer

	args := append([]string{p.cfg.Executable}, p.cfg.Args...)
	cmd := exec.CommandContext(ctx, p.cfg.Executable, p.cfg.Args...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	start := clock.Now(ctx)
	logging.Debugf(ctx, "Running the credential helper: %q", args)
	err := cmd.Run()
	logging.Debugf(ctx, "Credential helper call finished in %s", clock.Since(ctx, start))

	if err != nil {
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

	if dt := tok.Expiry.Sub(clock.Now(ctx)); dt < 0 {
		logCredHelperErr(ctx, "The credential helper is misbehaving", errors.Fmt("the returned token is already expired"), &stderr)
		return nil, errors.Fmt("the credential helper returned expired token (it expired %s ago)", -dt)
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
			return nil, errors.Fmt("\"Authorization\" header value doesn't match the token")
		case len(out.Headers) > 1:
			return nil, errors.Fmt("the output has headers other than \"Authorization\", this is not supported")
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
