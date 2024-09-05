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

	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestRegisterOptions(t *testing.T) {
	t.Parallel()

	t.Run(`SkipFrames`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}

		MustRegisterStruct[*struct{}](&r, "a")
		MustRegisterStruct[*struct{}](&r, "b", OptSkipFrames(1))

		regs := r.listRegistrations()
		assert.That(t, regs["a"].InputLocation, should.ContainSubstring("register_test.go"))
		// parent of "b" will be in go testing guts, likely testing.go
		assert.That(t, regs["b"].InputLocation, should.NotContainSubstring("register_test.go"))
	})

	t.Run(`IgnoreUnknownFields`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}
		s := MustRegisterStruct[*struct {
			Field int
		}](&r, "ns", OptIgnoreUnknownFields())

		state, err := r.Instantiate(InstOptInitialState(mustStruct(map[string]any{
			"ns": map[string]any{
				"Field": 100,
				"other": "hi",
			},
		})))
		assert.That(t, err, should.ErrLike(nil))

		assert.That(t, s.InputValue(state), should.Match(&struct {
			Field int
		}{Field: 100}))
	})

	t.Run(`UseJSONNames`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}
		s := MustRegisterProto[*buildbucketpb.Build](&r, "", OptUseJSONNames())

		state, err := r.Instantiate()
		assert.That(t, err, should.ErrLike(nil))

		s.MutateOutput(state, func(b *buildbucketpb.Build) (mutated bool) {
			b.CreatedBy = "someone"
			return true
		})

		s.MutateOutput(state, func(b *buildbucketpb.Build) (mutated bool) {
			b.CreatedBy += "else"
			return true
		})

		out, vers := state.Serialize()
		assert.That(t, vers, should.Equal[int64](2))
		assert.That(t, out, should.Match(mustStruct(map[string]any{
			"createdBy": "someoneelse",
		})))
	})

	t.Run(`InputOnly`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}
		p := MustRegisterProto[*buildbucketpb.Build](&r, "", OptInputOnly())
		state, err := r.Instantiate(InstOptInitialState(mustStruct(map[string]any{
			"id": 12345,
		})))
		assert.That(t, err, should.ErrLike(nil))

		assert.That(t, func() {
			p.MutateOutput(state, func(b *buildbucketpb.Build) (mutated bool) {
				panic("never reached")
			})
		}, should.PanicLikeString("Input-only"))

		assert.That(t, p.InputValue(state), should.Match(&buildbucketpb.Build{
			Id: 12345,
		}))
	})

	t.Run(`OutputOnly`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}
		p := MustRegisterProto[*buildbucketpb.Build](&r, "", OptOutputOnly())
		state, err := r.Instantiate()
		assert.That(t, err, should.ErrLike(nil))

		assert.That(t, func() {
			p.InputValue(state)
		}, should.PanicLikeString("Output-only"))

		p.MutateOutput(state, func(b *buildbucketpb.Build) (mutated bool) {
			b.Id = 12345
			return true
		})
	})
}

func TestRegisterProto(t *testing.T) {
	t.Parallel()

	r := Registry{}
	top := MustRegisterProto[*buildbucketpb.Build](&r, "")
	sub := MustRegisterProto[*buildbucketpb.Build](&r, "sub")

	state, err := r.Instantiate()
	assert.That(t, err, should.ErrLike(nil))

	top.MutateOutput(state, func(b *buildbucketpb.Build) (mutated bool) {
		b.Id = 12345
		return true
	})

	sub.MutateOutput(state, func(b *buildbucketpb.Build) (mutated bool) {
		b.Id = 54321
		return true
	})

	combined, _ := state.Serialize()
	assert.That(t, combined, should.Match(mustStruct(map[string]any{
		"id": "12345",
		"sub": map[string]any{
			"id": "54321",
		},
	})))
}

func TestRegisterStruct(t *testing.T) {
	t.Parallel()

	r := Registry{}
	top := MustRegisterStruct[*struct {
		Id int
	}](&r, "")
	sub := MustRegisterStruct[*struct {
		Id int
	}](&r, "sub")

	state, err := r.Instantiate()
	assert.That(t, err, should.ErrLike(nil))

	top.MutateOutput(state, func(s *struct{ Id int }) (mutated bool) {
		s.Id = 12345
		return true
	})

	sub.MutateOutput(state, func(s *struct{ Id int }) (mutated bool) {
		s.Id = 54321
		return true
	})

	combined, _ := state.Serialize()
	assert.That(t, combined, should.Match(mustStruct(map[string]any{
		"Id": 12345,
		"sub": map[string]any{
			"Id": 54321,
		},
	})))
}
