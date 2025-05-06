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
	"strconv"
	"strings"
	"text/scanner"
	"time"
	"unicode"

	"golang.org/x/oauth2"

	"go.chromium.org/luci/auth/internal"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/data/stringset"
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
	// extra headers are not supported.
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
//
// Note that whitespace outside of quoted string is insignificant. For example,
// "protocol = reclient exec = /usr/bin/credhelper" is technically a valid spec
// as well. But the recommended format is to skip whitespace in "key=val" pairs.
func ParseCredentialHelperSpec(spec string) (*CredentialHelper, error) {
	s := (&scanner.Scanner{}).Init(strings.NewReader(spec))
	s.Mode = scanner.ScanIdents | scanner.ScanStrings

	// Any rune can be a part of an identifier as long as it is not syntactically
	// significant. The syntax has special handling for spaces, `=` and quoted
	// strings (as long as they are quoted by `"`).
	//
	// Note we stop recognizing "=" when parsing position arguments, see below
	// where s.IsIdentRune is reassigned (this is OK to do per scanner.Scanner
	// doc).
	s.IsIdentRune = func(ch rune, i int) bool {
		return !unicode.IsSpace(ch) && ch != '=' && ch != '"'
	}

	// Sets a sticky error that terminates the parsing loop.
	var scanErr error
	setScanErr := func(msg string, args ...any) {
		pos := s.Position
		if !pos.IsValid() {
			pos = s.Pos()
		}
		scanErr = errors.Fmt("offset %d: "+msg, append([]any{pos.Offset}, args...)...)
	}

	// This callback is called by scanner.Scanner internally on errors.
	s.Error = func(s *scanner.Scanner, msg string) { setScanErr("%s", msg) }

	const (
		stateKey = iota // before "key" in "key=value"
		stateEq         // before "=" in "key=value"
		stateVal        // before "value" in "key=value"
		stateArg        // before a positional argument (after parsing "exec" kwarg)
	)
	state := stateKey
	lastKey := ""

	knownKeys := stringset.NewFromSlice("protocol", "exec")
	kwargs := map[string]string{}
	args := []string{}

	for tok := s.Scan(); tok != scanner.EOF && scanErr == nil; tok = s.Scan() {
		txt := s.TokenText()
		if tok == scanner.String {
			var err error
			if txt, err = strconv.Unquote(txt); err != nil {
				// This probably is impossible, since scanner.Scanner parses quoted
				// strings already to know when they end, but keep it in case there's
				// some discrepancy.
				setScanErr("bad string literal %q: %s", txt, err)
				break
			}
		}

		switch state {
		case stateKey:
			if tok == scanner.Ident {
				state = stateEq
				if knownKeys.Has(txt) {
					lastKey = txt
				} else {
					setScanErr("unknown option %q", txt)
				}
			} else {
				setScanErr("expecting an identifier, but got %s", scanner.TokenString(tok))
			}

		case stateEq:
			if tok == '=' {
				state = stateVal
			} else {
				setScanErr("expecting \"=\", but got %s", scanner.TokenString(tok))
			}

		case stateVal:
			if tok == scanner.Ident || tok == scanner.String {
				kwargs[lastKey] = txt
				if lastKey == "exec" {
					state = stateArg
					// When parsing positional arguments "=" are not significant anymore
					// and should be considered a part of an identifier.
					s.IsIdentRune = func(ch rune, i int) bool {
						return !unicode.IsSpace(ch) && ch != '"'
					}
				} else {
					state = stateKey
				}
			} else {
				setScanErr("expecting an identifier or a string, but got %s", scanner.TokenString(tok))
			}

		case stateArg:
			if tok == scanner.Ident || tok == scanner.String {
				args = append(args, txt)
			} else {
				// This should be impossible, since we changed IsIdentRune to accept
				// "=" as a part of an identifier (which leaves only Ident and String
				// as possible tokens).
				setScanErr("expecting an identifier or a string, but got %s", scanner.TokenString(tok))
			}
		}
	}

	switch {
	case scanErr != nil:
		return nil, scanErr
	case state != stateArg:
		return nil, errors.Fmt("the spec is incomplete, expecting something like \"protocol=<value> exec=<path>\"")
	case kwargs["protocol"] == "":
		return nil, errors.Fmt("missing required \"protocol=...\" option")
	case kwargs["exec"] == "":
		return nil, errors.Fmt("missing required \"exec=...\" option")
	}

	// Validate "protocol" is known right now. Note that we can't validate "exec",
	// since theoretically the caller may change PATH before constructing
	// *credHelperTokenProvider.
	if _, err := externalHandler(CredentialHelperProtocol(kwargs["protocol"])); err != nil {
		return nil, err
	}

	return &CredentialHelper{
		Protocol:   CredentialHelperProtocol(kwargs["protocol"]),
		Executable: kwargs["exec"],
		Args:       args,
	}, nil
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
	handler, err := externalHandler(cfg.Protocol)
	if err != nil {
		return nil, err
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

// externalHandler picks an output handler based on the protocol.
func externalHandler(protocol CredentialHelperProtocol) (func([]byte) (*oauth2.Token, error), error) {
	switch protocol {
	case CredentialHelperReclient:
		return reclientHandler, nil
	default:
		return nil, errors.Fmt("unrecognized credential helper protocol %q", protocol)
	}
}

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
