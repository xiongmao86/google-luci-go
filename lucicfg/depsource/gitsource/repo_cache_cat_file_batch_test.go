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

package gitsource

import (
	"context"
	"testing"

	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/check"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestCatFileBatchLazy(t *testing.T) {
	t.Parallel()

	t.Run("ok", func(t *testing.T) {
		t.Parallel()
		if testing.Short() {
			t.Skip("long test")
		}

		repo := currentRepoCache(t)

		// This picks an arbitrary commit/file to pull through the cache.
		kind, dat, err := repo.batchProcLazy.catFile(
			context.Background(), "5745b5f6018382d36767c5399c936e6356782cc4:lucicfg/README.md")
		assert.NoErr(t, err)

		check.That(t, kind.String(), should.Equal("BlobKind"))                 // for coverage
		check.That(t, ObjectKind(-1).String(), should.Equal("ObjectKind(-1)")) // for coverage

		check.That(t, kind, should.Equal(BlobKind))
		check.Loosely(t, dat, should.HaveLength(8176))
	})

	t.Run("missing", func(t *testing.T) {
		t.Parallel()

		repo := currentRepoCache(t)

		_, _, err := repo.batchProcLazy.catFile(
			context.Background(), "deadbeef82d36767c5399c936e6356782cc4:noexist")
		assert.ErrIsLike(t, err, "object is missing")
	})

	t.Run("ambiguous", func(t *testing.T) {
		t.Parallel()

		repo := currentRepoCache(t)

		// there are two actual objects whose hashes start with `beef`
		kind, _, err := repo.batchProcLazy.catFile(
			context.Background(), "beef90088b8b790fc0d36a43a81f9a64580ed96c")
		assert.NoErr(t, err)
		assert.That(t, kind, should.Equal(BlobKind))

		kind, _, err = repo.batchProcLazy.catFile(
			context.Background(), "beef340f1c8525e1917e544ae43643e7a400d46a")
		assert.NoErr(t, err)
		assert.That(t, kind, should.Equal(BlobKind))

		_, _, err = repo.batchProcLazy.catFile(
			context.Background(), "beef")
		assert.ErrIsLike(t, err, "ambiguous")

		t.Run("non-lazy", func(t *testing.T) {
			t.Parallel()

			// can pull blob we know about
			kind, dat, err := repo.batchProc.catFile(
				context.Background(), "beef340f1c8525e1917e544ae43643e7a400d46a")
			assert.NoErr(t, err)
			check.That(t, kind, should.Equal(BlobKind))
			check.Loosely(t, dat, should.HaveLength(12975))

			// but we immediately fail to pull another blob which exists, but we
			// haven't pulled in yet.
			_, _, err = repo.batchProc.catFile(
				context.Background(), "dead36af598c6e8b16f81b189736f12133b5b621")
			assert.ErrIsLike(t, err, "missing")
		})
	})
}
