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
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math/rand"
	"strings"
	"testing"

	api "go.chromium.org/luci/cipd/api/cipd/v1"
	"go.chromium.org/luci/cipd/common/cipderr"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

const (
	alphabet            = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ01234567890_____-----.."
	formatDetectorSeed  = 123456789
	formatVersionTarget = "1.2.3.4"
)

func generateManifest(numFiles int64) *Manifest {
	rnd := rand.New(rand.NewSource(formatDetectorSeed))
	mkBytes := func(count int) []byte {
		ret := make([]byte, 8*((count/8)+1))
		for i := 0; i < (count / 8); i += 8 {
			binary.LittleEndian.PutUint64(ret[i:i+8], rnd.Uint64())
		}
		return ret[:count]
	}
	mkSegment := func() string {
		chars := make([]byte, rnd.Intn(16))
		for i := range chars {
			chars[i] = alphabet[rand.Intn(len(alphabet))]
		}
		return string(chars)
	}
	mkPathlike := func() string {
		segments := make([]string, rnd.Intn(10))
		for i := range segments {
			segments[i] = mkSegment()
		}
		return strings.Join(segments, "/")
	}
	mkWinAttrs := func() string {
		if rnd.Intn(128) == 0 {
			sample := []string{
				"SH",
				"S",
				"S",
				"S",
				"S",
			}
			return sample[rnd.Intn(len(sample))]
		}
		return ""
	}
	mkHash := func() string {
		dat := make([]byte, 0, 1+256/8)
		dat = append(dat, byte(api.HashAlgo_HASH_ALGO_UNSPECIFIED))
		dat = append(dat, mkBytes(256)...)
		return base64.RawURLEncoding.EncodeToString(dat)
	}

	files := make([]FileInfo, numFiles)
	for i := range files {
		hash := ""
		symlink := ""
		if rnd.Intn(128) == 0 {
			symlink = mkPathlike()
		} else {
			hash = mkHash()
		}

		files[i] = FileInfo{
			Name:       mkPathlike(),
			Size:       rnd.Uint64(),
			Executable: rnd.Intn(2) == 0,
			Writable:   rnd.Intn(2) == 0,
			ModTime:    rnd.Int63(),
			WinAttrs:   mkWinAttrs(),
			Symlink:    symlink,
			Hash:       hash,
		}
	}

	return &Manifest{
		FormatVersion: formatVersionTarget,
		PackageName:   mkPathlike(),
		VersionFile:   mkPathlike(),
		InstallMode:   InstallModeCopy,
		Files:         files,
	}
}

func setup(b *testing.B) []byte {
	manifest := generateManifest(1000)
	var buf bytes.Buffer
	err := WriteManifest(manifest, &buf)
	assert.That(b, err, should.ErrLike(nil))

	return buf.Bytes()
}

// BenchmarkDetectorStruct checks the performance of deserializing a large
// manifest to a minimal struct just containing `format_version`.
//
// Sample:
//
//	# 2019 MacBookPro
//	goos: darwin
//	goarch: amd64
//	pkg: go.chromium.org/luci/cipd/client/cipd/pkg
//	cpu: Intel(R) Core(TM) i9-9980HK CPU @ 2.40GHz
//	BenchmarkDetectorStruct-16           409           2744532 ns/op
func BenchmarkDetectorStruct(b *testing.B) {
	text := setup(b)

	type FV struct {
		FormatVersion string `json:"format_version"`
	}

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		b.StartTimer()
		var fv FV
		err := json.Unmarshal(text, &fv)
		assert.That(b, err, should.ErrLike(nil))

		assert.That(b, fv.FormatVersion, should.Equal(formatVersionTarget))
		b.StopTimer()
	}
}

// BenchmarkDetectorStruct checks the performance of deserializing a large
// manifest to a map of string->json.RawMessage.
//
// Sample:
//
//	# 2019 MacBookPro
//	goos: darwin
//	goarch: amd64
//	pkg: go.chromium.org/luci/cipd/client/cipd/pkg
//	cpu: Intel(R) Core(TM) i9-9980HK CPU @ 2.40GHz
//	BenchmarkDetectorRaw-16              444           2905109 ns/op
func BenchmarkDetectorRaw(b *testing.B) {
	text := setup(b)

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		b.StartTimer()
		var dest map[string]json.RawMessage
		err := json.Unmarshal(text, &dest)
		assert.That(b, err, should.ErrLike(nil))

		raw := dest["format_version"]
		rslt := string(raw[1 : len(raw)-1])
		assert.That(b, rslt, should.Equal(formatVersionTarget))
		b.StopTimer()
	}
}

// BenchmarkDetectorScan checks the performance of partially deserializing a large
// manifest to extract format_version from the first 128 bytes.
//
// This is ~3 orders of magnitude faster than the struct/raw methods above, and
// so is the currently selected algorithm.
//
// The downsides of this approach are:
//   - it can return success for an invalid JSON document.
//   - it requires the format_version to appear as the first field of the JSON
//     object.
//
// Sample:
//
//	# 2019 MacBookPro
//	goos: darwin
//	goarch: amd64
//	pkg: go.chromium.org/luci/cipd/client/cipd/pkg
//	cpu: Intel(R) Core(TM) i9-9980HK CPU @ 2.40GHz
//	BenchmarkDetectorScan-16          421840              3015 ns/op
func BenchmarkDetectorScan(b *testing.B) {
	text := setup(b)

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		b.StartTimer()
		version, err := detectFormat(text)
		assert.That(b, err, should.ErrLike(nil))

		assert.That(b, version, should.Equal(formatVersionTarget))

		b.StopTimer()
	}
}

// TestFormatDetector ensures that the manifest serialization format that we
// currently use is compatible with detectFormat().
//
// Serialization relies on things like encoding/json and protojson which don't
// guarantee anything in particular about the output format, other than that
// it's valid JSON (or JSONPB).
//
// This test should catch issues if any new version of a dependency breaks the
// detectFormat implementation.
func TestFormatDetector(t *testing.T) {
	t.Parallel()

	t.Run(`Current Manifest Version`, func(t *testing.T) {
		t.Parallel()
		var buf bytes.Buffer

		manifest := generateManifest(10)
		manifest.FormatVersion = "canary-value"

		assert.That(t, WriteManifest(manifest, &buf), should.ErrLike(nil))

		vers, err := detectFormat(buf.Bytes())
		assert.That(t, err, should.ErrLike(nil))
		assert.That(t, vers, should.Equal("canary-value"))
	})

	t.Run(`Errors`, func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name    string
			json    string
			errlike string
		}{
			{"array", "[100]", "expected `{`"},
			{"bad object", `{100: "morp"}`, "reading format_version"},
			{"bad key", `{"other": "morp"}`, `expected "format_version", got "other"`},
			{"bad version", `{"format_version": 100}`, `decoding version`},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				_, err := detectFormat([]byte(tc.json))
				assert.That(t, err, should.ErrLike(tc.errlike))
				assert.That(t, cipderr.ToCode(err), should.Equal(cipderr.BadArgument))
			})
		}
	})

}
