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

package errtag

import (
	"errors"
	"testing"

	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestErrTag(t *testing.T) {
	t.Parallel()

	t.Run(`basic boolean`, func(t *testing.T) {
		btag := MakeBool("something")
		otag := MakeBool("unrelated")

		t.Run(`absent`, func(t *testing.T) {
			err := otag.Apply(errors.New("meep"))
			val, ok := btag.GetValue(err)
			assert.That(t, ok, should.BeFalse)
			assert.That(t, val, should.BeTrue)

			assert.That(t, btag.In(err), should.BeFalse)
		})

		t.Run(`present`, func(t *testing.T) {
			err := btag.Apply(errors.New("meep"))
			val, ok := btag.GetValue(err)
			assert.That(t, ok, should.BeTrue)
			assert.That(t, val, should.BeTrue)

			assert.That(t, btag.In(err), should.BeTrue)
		})

		t.Run(`override`, func(t *testing.T) {
			core := errors.New("meep")
			err := btag.SetValue(btag.Apply(core), false)
			val, ok := btag.GetValue(err)
			assert.That(t, ok, should.BeTrue)
			assert.That(t, val, should.BeFalse)

			assert.That(t, btag.In(err), should.BeFalse)

			assert.That(t, err, should.ErrLike(core))
		})
	})

	t.Run(`basic string`, func(t *testing.T) {
		btag := Make("something", "ohai")

		t.Run(`absent`, func(t *testing.T) {
			err := errors.New("meep")
			val, ok := btag.GetValue(err)
			assert.That(t, ok, should.BeFalse)
			assert.That(t, val, should.Equal("ohai"))

			assert.That(t, btag.In(err), should.BeFalse)
		})

		t.Run(`present`, func(t *testing.T) {
			err := btag.Apply(errors.New("meep"))
			val, ok := btag.GetValue(err)
			assert.That(t, ok, should.BeTrue)
			assert.That(t, val, should.Equal("ohai"))

			assert.That(t, btag.In(err), should.BeTrue)
		})

		t.Run(`override`, func(t *testing.T) {
			core := errors.New("meep")
			err := btag.SetValue(btag.Apply(core), "nope")
			val, ok := btag.GetValue(err)
			assert.That(t, ok, should.BeTrue)
			assert.That(t, val, should.Equal("nope"))

			assert.That(t, btag.In(err), should.BeFalse)

			assert.That(t, err, should.ErrLike(core))
		})
	})
}
