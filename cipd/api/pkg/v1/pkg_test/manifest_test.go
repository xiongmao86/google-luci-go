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

package pkg_test

import (
	"testing"

	"go.chromium.org/luci/cipd/api/pkg/v1"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"google.golang.org/protobuf/encoding/protojson"
)

const manifestV1Sample = `{
	"format_version": "1.1",
	"package_name": "some/package/linux-amd64",
	"version_file": ".cipdversion/package.json",
	"install_mode": "copy",
	"actual_install_mode": "symlink",
	"files": [
	  {
			"name": "unixfile",
			"size": 123,
			"executable": true,
			"writable": true,
			"mod_time": 123456789000,
			"hash": "uKvXmaDiRvRpKjkKVcLWqchDEvwUZKynE0A0IyejVVkC"
		},
	  {
			"name": "unixlink",
			"symlink": "unixfile"
		},
		{
			"name": "winfile",
			"size": 321,
			"writable": true,
			"mod_time": 123456789000,
			"win_attrs": "SH",
			"hash": "Oli962UrQXpuhWSjGckzKCoErheH2xJhNSL4KNZ_xIIC"
		}
	]
}`

func TestManifestParse(t *testing.T) {
	m := &pkg.Manifest{}
	assert.That(t, protojson.Unmarshal([]byte(manifestV1Sample), m), should.ErrLike(nil))
	assert.That(t, m, should.Match(&pkg.Manifest{
		FormatVersion:     "1.1",
		PackageName:       "some/package/linux-amd64",
		VersionFile:       ".cipdversion/package.json",
		InstallMode:       "copy",
		ActualInstallMode: "symlink",
		Files: []*pkg.FileInfo{
			{Name: "unixfile", Size: 123, Executable: true, Writable: true, ModTime: 123456789000, Hash: "uKvXmaDiRvRpKjkKVcLWqchDEvwUZKynE0A0IyejVVkC"},
			{Name: "unixlink", Symlink: "unixfile"},
			{Name: "winfile", Size: 321, Writable: true, ModTime: 123456789000, WinAttrs: "SH", Hash: "Oli962UrQXpuhWSjGckzKCoErheH2xJhNSL4KNZ_xIIC"},
		},
	}))
}
