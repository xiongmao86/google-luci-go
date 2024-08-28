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
	"bytes"
	"encoding/json"

	"go.chromium.org/luci/cipd/common/cipderr"
	"go.chromium.org/luci/common/errors"
)

// detectFormat reads the "format_version" field from the JSON encoded in `blob`.
//
// This assumes that the JSON must start with, exactly (ignoring whitespace):
//
//	{ "format_version": <the version as a string>
func detectFormat(blob []byte) (string, error) {
	dec := json.NewDecoder(bytes.NewBuffer(blob))

	tok, err := dec.Token()
	if err != nil {
		return "", errors.Annotate(err, "reading `{`").Tag(cipderr.BadArgument).Err()
	}
	if tok != json.Delim('{') {
		return "", errors.
			Reason("offset %d: expected `{`, got %q", dec.InputOffset(), tok).
			Tag(cipderr.BadArgument).Err()
	}

	tok, err = dec.Token()
	if err != nil {
		return "", errors.Annotate(err, "offset %d: reading format_version", dec.InputOffset()).Tag(cipderr.BadArgument).Err()
	}
	if tok != "format_version" {
		return "", errors.
			Reason("offset %d: expected \"format_version\", got %q", dec.InputOffset(), tok).
			Tag(cipderr.BadArgument).Err()
	}

	var version string
	err = errors.Annotate(dec.Decode(&version), "offset %d: decoding version", dec.InputOffset()).Tag(cipderr.BadArgument).Err()
	return version, err
}
