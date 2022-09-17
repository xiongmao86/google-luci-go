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

// Package lex64 is a base64 encoding that preserves lexicographic ordering of
// bytestrings.
// It does this by using the alphanumeric characters, _, . and - as an alphabet.
//  - is used as padding since it is the smallest character.
// The codec with padding preserves comparisons and has roundtrip equality.
// The codec without padding never reverses a comparison.
//
// This package has two versions of the alphabet. V2 is the default and
// is URL-safe.
// V1 is legacy and is not URL-safe because it contains '='.
package lex64

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
)

// Scheme identifies the alphabet being used and whether or not it has padding.
type Scheme string

const (
	V1            Scheme = "v1"
	V1NoPadding   Scheme = "v1+nopad"
	V2            Scheme = "v2"
	V2NoPadding   Scheme = "v2+nopad"
	DefaultScheme Scheme = V2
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

var encodings = map[Scheme]*base64.Encoding{
	V1:          base64.NewEncoding(alphabetV1).WithPadding('-'),
	V1NoPadding: base64.NewEncoding(alphabetV1).WithPadding(base64.NoPadding),
	V2:          base64.NewEncoding(alphabetV2).WithPadding('-'),
	V2NoPadding: base64.NewEncoding(alphabetV2).WithPadding(base64.NoPadding),
}

// encodingSettings stores the optional arguments for public-facing functions in this package.
type encodingSettings struct {
	scheme Scheme
}

// Apply the default values to an encodingSettings.
func (s *encodingSettings) applyDefaults() {
	if s.scheme == "" {
		s.scheme = DefaultScheme
	}
}

// An encodingOption is one of the individual that set a value on encodingSettings.
type encodingOption func(*encodingSettings)

func (s *encodingSettings) getEncoding() *base64.Encoding {
	if s == nil {
		return encodings[DefaultScheme]
	}
	return encodings[s.scheme]
}

func WithScheme(scheme Scheme) encodingOption {
	return func(s *encodingSettings) {
		s.scheme = scheme
	}
}

// getEncoding gets the encoding, parameterized by whether
// we want padding or not.
func getEncoding(os ...encodingOption) (*base64.Encoding, error) {
	s := encodingSettings{}
	s.applyDefaults()
	for _, o := range os {
		o(&s)
	}
	enc := s.getEncoding()
	if enc == nil {
		return nil, fmt.Errorf("invalid lex64 version %q", s.scheme)
	}
	return enc, nil
}

// Encode takes an array of bytes and converts it to a UTF-8 string
// encoded in lexicographic base64.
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

// Decode takes a lexicographic base64 string and converts it to an array of
// bytes.
func Decode(encoded string, os ...encodingOption) ([]byte, error) {
	encoding, err := getEncoding(os...)
	if err != nil {
		return nil, err
	}
	output := make([]byte, encoding.DecodedLen(len(encoded)))
	decoder := base64.NewDecoder(encoding, strings.NewReader(encoded))
	n, err := decoder.Read(output)
	if err != nil && err != io.EOF {
		return nil, err
	}
	out := output[:n]
	return out, nil
}
