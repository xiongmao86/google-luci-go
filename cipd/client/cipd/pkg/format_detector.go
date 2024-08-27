// Copyright 2024 The LUCI Authors.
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

package pkg

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"

	"go.chromium.org/luci/common/errors"
)

// detectFormat reads the "format_version" field from the JSON encoded in `buf`.
//
// This assumes that the JSON must start with, exactly (ignoring whitespace):
//
//	{ "format_version": <the version as a string>
//
// The buffer should be at the read position 0, and should have at least 64
// bytes of buffer. This function will Peek(64), and then detect the format
// within the first 64 bytes.
func detectFormat(buf *bufio.Reader) (string, error) {
	dat, err := buf.Peek(64)
	if err != nil && err != io.EOF {
		return "", errors.Annotate(err, "peeking").Err()
	}
	dec := json.NewDecoder(bytes.NewBuffer(dat))

	tok, err := dec.Token()
	if err != nil {
		return "", errors.Annotate(err, "reading `{`").Err()
	}
	if tok != json.Delim('{') {
		return "", errors.Reason("expected `{`, got %q at offset %d", tok, dec.InputOffset()).Err()
	}

	tok, err = dec.Token()
	if err != nil {
		return "", errors.Annotate(err, "reading format_version").Err()
	}
	if tok != "format_version" {
		return "", errors.Reason("expected `\"format_version\"`, got %q at offset %d", tok, dec.InputOffset()).Err()
	}

	var version string
	err = errors.Annotate(dec.Decode(&version), "decoding version").Err()
	return version, err
}
