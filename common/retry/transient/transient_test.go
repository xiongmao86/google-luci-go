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

package transient

import (
	"errors"
	"testing"

	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestTransientErr(t *testing.T) {
	t.Parallel()

	t.Run(`non-transient`, func(t *testing.T) {
		err := errors.New("morp")
		assert.That(t, Tag.In(err), should.BeFalse)
	})

	t.Run(`transient`, func(t *testing.T) {
		err := Tag.WrapError(errors.New("morp"))
		assert.That(t, Tag.In(err), should.BeTrue)
	})

	t.Run(`transient cleared`, func(t *testing.T) {
		err := Tag.Clear(Tag.WrapError(errors.New("morp")))
		assert.That(t, Tag.In(err), should.BeFalse)
	})

	t.Run(`transient re-applied`, func(t *testing.T) {
		base := errors.New("morp")
		err := Tag.WrapError(Tag.Clear(Tag.WrapError(base)))
		assert.That(t, Tag.In(err), should.BeTrue)
		assert.That(t, errors.Unwrap(err), should.Equal(base))
	})
}
