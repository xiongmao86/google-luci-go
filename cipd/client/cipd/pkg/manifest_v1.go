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
	"encoding/json"
	"io"

	"go.chromium.org/luci/cipd/common/cipderr"
	"go.chromium.org/luci/common/errors"
)

// parseManifestV1 supports parsing the following versions:
//
//   - 1 - original manifest format, ca. 2014 - b99728cadf1e03b5618e4308c88cf76cdf4e688e
//   - 1.1 - adds mtime and `writable` bits, ca. 2018 - 7ed42e5cd8886a738295152f9840f04d6a6eb17b
func parseManifestV1(r io.Reader) (*Manifest, error) {
	blob, err := io.ReadAll(r)
	if err != nil {
		return nil, errors.Annotate(err, "reading manifest file").Tag(cipderr.IO).Err()
	}
	var manifest Manifest
	if err := json.Unmarshal(blob, &manifest); err != nil {
		return nil, errors.Annotate(err, "parsing manifest").Tag(cipderr.BadArgument).Err()
	}
	return &manifest, nil
}
