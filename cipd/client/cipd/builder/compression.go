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

package builder

import (
	"fmt"
	"io"
	"strconv"

	"github.com/klauspost/compress/flate"
	"github.com/klauspost/compress/zip"
	"github.com/klauspost/compress/zstd"

	"go.chromium.org/luci/common/errors"
)

type CompressionMethod interface {
	fmt.Stringer

	zipCompressionMethod() uint16
	registerCompressor(*zip.Writer)
}

type CompressionMethodKind string

type compressionMethodStore struct{}

func (compressionMethodStore) zipCompressionMethod() uint16   { return zip.Store }
func (compressionMethodStore) registerCompressor(*zip.Writer) {}
func (compressionMethodStore) String() string                 { return "store" }

type compressionMethodDeflate struct{ level int }

func (m compressionMethodDeflate) zipCompressionMethod() uint16 { return zip.Deflate }
func (m compressionMethodDeflate) String() string {
	return fmt.Sprintf("deflate@%d", m.level)
}
func (m compressionMethodDeflate) registerCompressor(w *zip.Writer) {
	// TODO: a sync.Pool may save some unnecessary allocation.
	w.RegisterCompressor(m.zipCompressionMethod(), func(out io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(out, m.level)
	})
}

type compressionMethodZstd struct{ level zstd.EncoderLevel }

// From APPNOTE.TXT - .ZIP File Format Specification as of version 6.3.8 c.a.
// June 2020, `zstd` is officially compression method 93.
//
// ref: https://pkware.cachefly.net/webdocs/APPNOTE/APPNOTE-6.3.8.TXT
const ZipCompressionMethodZstd uint16 = 93

func (m compressionMethodZstd) zipCompressionMethod() uint16 { return ZipCompressionMethodZstd }
func (m compressionMethodZstd) String() string {
	return fmt.Sprintf("zstd@%s", m.level)
}
func (m compressionMethodZstd) registerCompressor(w *zip.Writer) {
	w.RegisterCompressor(m.zipCompressionMethod(), zstd.ZipCompressor(
		zstd.WithEncoderLevel(m.level),
		// zip has builtin crc - adding another gets us nothing
		zstd.WithEncoderCRC(false)))
}

var (
	// CompressionMethodStore is the same as:
	//   MakeCompressionMethod("store", "")
	CompressionMethodStore = compressionMethodStore{}

	// CompressionMethodDeflateDefault is the same as:
	//   MakeCompressionMethod("deflate", "5")
	CompressionMethodDeflateDefault = compressionMethodDeflate{5}

	// CompressionMethodZstdDefault is the same as:
	//   MakeCompressionMethod("zstd", "default"); Or
	//   MakeCompressionMethod("zstd", "3")
	CompressionMethodZstdDefault = compressionMethodZstd{zstd.SpeedDefault}
)

// MakeCompressionMethod returns a CompressionMethod suitable to the requested
// kind and level.
//
// Supported kinds:
//   - store (no compression) - level must be "" or "0"
//   - deflate - level must be a number between "1" and "9".
//     (for backwards compatibility, deflate@0 becomes "store")
//   - zstd - level must be a number between "1" and "22", or one of the
//     presets ("fastest", "default", "better", "best").
func MakeCompressionMethod(kind, level string) (CompressionMethod, error) {
	switch CompressionMethodKind(kind) {
	case "store":
		if level == "" || level == "0" {
			return compressionMethodStore{}, nil
		}
		return nil, errors.Fmt("store: compression level must be unset")

	case "deflate":
		if level == "0" {
			return compressionMethodStore{}, nil
		}
		if level == "" {
			return compressionMethodDeflate{5}, nil
		}
		levelInt, err := strconv.Atoi(level)
		if err != nil || levelInt < 0 || levelInt > 9 {
			return nil, errors.Fmt("deflate: invalid compression level: %q", level)
		}
		return compressionMethodDeflate{levelInt}, nil

	case "zstd":
		if level == "" {
			return compressionMethodZstd{zstd.SpeedDefault}, nil
		}
		ok, encLevel := zstd.EncoderLevelFromString(level)
		if ok {
			return compressionMethodZstd{encLevel}, nil
		}
		levelInt, err := strconv.Atoi(level)
		if err != nil || levelInt < 1 || levelInt > 22 {
			return nil, errors.Fmt("zstd: invalid compression level: %q", level)
		}
		return compressionMethodZstd{
			zstd.EncoderLevelFromZstd(levelInt),
		}, nil

	default:
		return nil, errors.Fmt("invalid compression method kind: %q", kind)
	}
}
