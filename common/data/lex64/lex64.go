// Copyright 2022 The LUCI Authors.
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

// Package lex64 is a base64 encoding that preserves lexicographic ordering of bytestrings.
// It does this by using the alphanumeric characters, _, . and - as an alphabet. - is
// used as padding since it is the smallest character.
// The codec with padding preserves comparisons and has roundtrip equality.
// The codec without padding never reverses a comparison.
//
// This package has two versions of the alphabet. V2 is the default and is URL-safe.
// V1 is legacy and is not URL-safe because it contains '='.
package lex64

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
)

// The alphabetV1 consists of the alphanumeric characters and = and _.
// The character '-' precedes all of these characters.
const alphabetV1 = "0123456789=ABCDEFGHIJKLMNOPQRSTUVWXYZ_abcdefghijklmnopqrstuvwxyz"

// The alphabetV2 consists of the alphanumeric characters and . and _.
// It does not contain '=' because '=' is not URL-safe.
// The character '-' precedes all of these characters.
//
// The non-alphanumeric unreserved characters are '.', '-', '_', and '~'.
// I need three of them, so I arbitrarily choose all but '~'.
const alphabetV2 = ".0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ_abcdefghijklmnopqrstuvwxyz"

// The version v1 is not URL-safe. The version v2 *is* URL-safe.
const latestVersion = "v2"

// lex64V1 uses '-' as padding. It appears before alphabet.
var lex64V1 = base64.NewEncoding(alphabetV1).WithPadding('-')

// lex64V1NoPadding does not pad the output. Without padding, we get better space usage but worse algebraic properties.
// Without padding, no comparisons are reversed, but sort order is not preserved in general.
// Without padding, we don't have round-trip equivalence.
var lex64V1NoPadding = base64.NewEncoding(alphabetV1).WithPadding(base64.NoPadding)

// lex64V2 uses '-' as padding. It appears before alphabet.
var lex64V2 = base64.NewEncoding(alphabetV2).WithPadding('-')

// lex64V2NoPadding does not pad the output. Without padding, we get better space usage but worse algebraic properties.
// Without padding, no comparisons are reversed, but sort order is not preserved in general.
// Without padding, we don't have round-trip equivalence.
var lex64V2NoPadding = base64.NewEncoding(alphabetV2).WithPadding(base64.NoPadding)

// encodingSettings stores the optional arguments for public-facing functions in this package.
type encodingSettings struct {
	// padding defaults to true.
	noPadding bool
	// version defaults to the latest version.
	version string
}

// Apply the default values to an encodingSettings.
func (s *encodingSettings) applyDefaults() {
	if s.version == "" {
		s.version = latestVersion
	}
}

// An encodingOption is one of the individual that set a value on encodingSettings.
type encodingOption func(*encodingSettings)

// Padding controls whether to add padding characters.
func Padding(padding bool) encodingOption {
	return func(s *encodingSettings) {
		s.noPadding = !padding
	}
}

// Version controls whether to use v1 or v2.
func Version(version string) encodingOption {
	return func(s *encodingSettings) {
		s.version = version
	}
}

// getEncoding gets the encoding, parameterized by whether we want padding or not.
func getEncoding(os ...encodingOption) (*base64.Encoding, error) {
	s := encodingSettings{}
	s.applyDefaults()
	for _, o := range os {
		o(&s)
	}
	if s.noPadding {
		switch s.version {
		case "v1":
			return lex64V1NoPadding, nil
		case "v2":
			return lex64V2NoPadding, nil
		default:
			return nil, fmt.Errorf("invalid lex64 version %q", s.version)
		}
	}
	switch s.version {
	case "v1":
		return lex64V1, nil
	case "v2":
		return lex64V2, nil
	default:
		return nil, fmt.Errorf("invalid lex64 version %q", s.version)
	}
}

// Encode takes an array of bytes and converts it to a UTF-8 string encoded in lexicographic base64.
func Encode(src []byte, os ...encodingOption) (string, error) {
	buf := new(bytes.Buffer)
	encoding, err := getEncoding(os...)
	if err != nil {
		return "", err
	}
	encoder := base64.NewEncoder(encoding, buf)
	_, err = encoder.Write(src)
	if err != nil {
		return "", err
	}
	if err := encoder.Close(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Decode takes a lexicographic base64 string and converts it to an array of bytes.
func Decode(encoded string, os ...encodingOption) ([]byte, error) {
	// Hardcoding the use of lex64V2 below is acceptable. The length of an encoded
	// string does not depend on the version of lex64 in use.
	output := make([]byte, lex64V2.DecodedLen(len(encoded)))
	encoding, err := getEncoding(os...)
	if err != nil {
		return nil, err
	}
	decoder := base64.NewDecoder(encoding, strings.NewReader(encoded))
	n, err := decoder.Read(output)
	if err != nil && err != io.EOF {
		return nil, err
	}
	out := output[:n]
	return out, nil
}
