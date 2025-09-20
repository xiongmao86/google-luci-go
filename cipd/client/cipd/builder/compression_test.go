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
	"testing"

	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestMakeCompressionMethod(t *testing.T) {
	t.Parallel()

	m, err := MakeCompressionMethod("store", "0")
	assert.NoErr(t, err)
	assert.Loosely(t, m, should.HaveType[compressionMethodStore])

	m, err = MakeCompressionMethod("store", "")
	assert.NoErr(t, err)
	assert.Loosely(t, m, should.HaveType[compressionMethodStore])

	m, err = MakeCompressionMethod("deflate", "0")
	assert.NoErr(t, err)
	assert.Loosely(t, m, should.HaveType[compressionMethodStore])

	m, err = MakeCompressionMethod("deflate", "1")
	assert.NoErr(t, err)
	assert.Loosely(t, m, should.HaveType[compressionMethodDeflate])
	assert.That(t, m.(compressionMethodDeflate).level, should.Equal(1))

	m, err = MakeCompressionMethod("deflate", "")
	assert.NoErr(t, err)
	assert.Loosely(t, m, should.HaveType[compressionMethodDeflate])
	assert.That(t, m.(compressionMethodDeflate).level, should.Equal(5))

	m, err = MakeCompressionMethod("deflate", "9")
	assert.NoErr(t, err)
	assert.Loosely(t, m, should.HaveType[compressionMethodDeflate])
	assert.That(t, m.(compressionMethodDeflate).level, should.Equal(9))

	_, err = MakeCompressionMethod("store", "1")
	assert.ErrIsLike(t, err, "store: compression level must be unset")

	_, err = MakeCompressionMethod("deflate", "stuff")
	assert.ErrIsLike(t, err, "deflate: invalid compression level: \"stuff\"")

	_, err = MakeCompressionMethod("deflate", "100")
	assert.ErrIsLike(t, err, "deflate: invalid compression level: \"100\"")
}
