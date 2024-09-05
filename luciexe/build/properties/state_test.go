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

package properties

import (
	"testing"

	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestStateSerialize(t *testing.T) {
	t.Parallel()

	t.Run(`no top-level`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}
		p := MustRegisterStruct[*struct{ Id int }](&r, "sub")
		state, err := r.Instantiate()

		assert.That(t, err, should.ErrLike(nil))
		p.MutateOutput(state, func(s *struct{ Id int }) (mutated bool) {
			s.Id = 200
			return true
		})

		out, _ := state.Serialize()
		assert.That(t, out, should.Match(mustStruct(map[string]any{
			"sub": map[string]any{
				"Id": 200,
			},
		})))
	})

	t.Run(`skip empty sub`, func(t *testing.T) {
		r := Registry{}
		top := MustRegisterStruct[*struct{ Id int }](&r, "")

		sub := MustRegisterStruct[*struct {
			Id int `json:",omitempty"`
		}](&r, "sub")
		state, err := r.Instantiate()

		assert.That(t, err, should.ErrLike(nil))
		top.MutateOutput(state, func(s *struct{ Id int }) (mutated bool) {
			s.Id = 200
			return true
		})

		out, _ := state.Serialize()
		assert.That(t, out, should.Match(mustStruct(map[string]any{
			"Id": 200,
			// sub is omitted because it is empty
		})))

		sub.MutateOutput(state, func(s *struct {
			Id int "json:\",omitempty\""
		}) (mutated bool) {
			s.Id = 1234
			return true
		})

		out, _ = state.Serialize()
		assert.That(t, out, should.Match(mustStruct(map[string]any{
			"Id": 200,
			"sub": map[string]any{
				"Id": 1234,
			},
		})))
	})

	t.Run(`leftover fields`, func(t *testing.T) {
		t.Parallel()

		t.Run(`leftover error`, func(t *testing.T) {
			t.Parallel()

			r := Registry{}
			_, err := r.Instantiate(InstOptInitialState(mustStruct(map[string]any{
				"extra": 100,
			})))
			assert.That(t, err, should.ErrLike("no top-level group registered"))
		})

		t.Run(`ignore leftovers`, func(t *testing.T) {
			t.Parallel()

			r := Registry{}
			_, err := r.Instantiate(InstOptInitialState(mustStruct(map[string]any{
				"extra": 100,
			})), InstOptIgnoreLeftoverFields())
			assert.That(t, err, should.ErrLike(nil))
		})
	})
}
