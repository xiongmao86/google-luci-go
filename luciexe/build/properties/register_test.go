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
	"encoding/json"
	"testing"

	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestRegisterOptions(t *testing.T) {
	t.Parallel()

	t.Run(`SkipFrames`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}

		MustRegister[*struct{}](&r, "a")
		MustRegister[*struct{}](&r, "b", OptSkipFrames(1))

		regs := r.listRegistrations()
		assert.That(t, regs["a"].InputLocation, should.ContainSubstring("register_test.go"))
		// parent of "b" will be in go testing guts, likely testing.go
		assert.That(t, regs["b"].InputLocation, should.NotContainSubstring("register_test.go"))
	})

	t.Run(`IgnoreUnknownFields`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}
		s := MustRegister[*struct {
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
		s := MustRegister[*buildbucketpb.Build](&r, "", OptProtoUseJSONNames())

		state, err := r.Instantiate()
		assert.That(t, err, should.ErrLike(nil))

		s.OutputValue(state, func(b *buildbucketpb.Build) (mutated bool) {
			b.CreatedBy = "someone"
			return true
		})

		s.OutputValue(state, func(b *buildbucketpb.Build) (mutated bool) {
			b.CreatedBy += "else"
			return true
		})

		out, vers, err := state.Serialize()
		assert.That(t, err, should.ErrLike(nil))
		assert.That(t, vers, should.Equal[int64](2))
		assert.That(t, out, should.Match(mustStruct(map[string]any{
			"createdBy": "someoneelse",
		})))
	})

	t.Run(`InputOnly`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}
		p := MustRegister[*buildbucketpb.Build](&r, "", OptInputOnly())
		state, err := r.Instantiate(InstOptInitialState(mustStruct(map[string]any{
			"id": 12345,
		})))
		assert.That(t, err, should.ErrLike(nil))

		assert.That(t, func() {
			p.OutputValue(state, func(b *buildbucketpb.Build) (mutated bool) {
				panic("never reached")
			})
		}, should.PanicLikeString("input-only"))

		assert.That(t, p.InputValue(state), should.Match(&buildbucketpb.Build{
			Id: 12345,
		}))
	})

	t.Run(`OutputOnly`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}
		p := MustRegister[*buildbucketpb.Build](&r, "", OptOutputOnly())
		state, err := r.Instantiate()
		assert.That(t, err, should.ErrLike(nil))

		assert.That(t, func() {
			p.InputValue(state)
		}, should.PanicLikeString("output-only"))

		p.OutputValue(state, func(b *buildbucketpb.Build) (mutated bool) {
			b.Id = 12345
			return true
		})
	})
}

func TestRegister(t *testing.T) {
	t.Parallel()

	t.Run(`proto`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}
		top := MustRegister[*buildbucketpb.Build](&r, "")
		sub := MustRegister[*buildbucketpb.Build](&r, "sub")

		state, err := r.Instantiate()
		assert.That(t, err, should.ErrLike(nil))

		top.OutputValue(state, func(b *buildbucketpb.Build) (mutated bool) {
			b.Id = 12345
			return true
		})

		sub.OutputValue(state, func(b *buildbucketpb.Build) (mutated bool) {
			// This ensures that we are using jsonpb - otherwise if this is encoded
			// with encoding/json, this will show up in the output as:
			//   {"seconds": <number>, "nanos": <number>}
			b.CreateTime = timestamppb.New(testclock.TestRecentTimeUTC)
			return true
		})

		combined, _, err := state.Serialize()
		assert.That(t, err, should.ErrLike(nil))
		assert.That(t, combined, should.Match(mustStruct(map[string]any{
			"id": "12345",
			"sub": map[string]any{
				"create_time": "2016-02-03T04:05:06.000000007Z",
			},
		})))
	})

	t.Run(`struct`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}
		top := MustRegister[*struct {
			ID int
		}](&r, "")
		sub := MustRegister[*struct {
			ID int
		}](&r, "sub")

		state, err := r.Instantiate()
		assert.That(t, err, should.ErrLike(nil))

		top.OutputValue(state, func(s *struct{ ID int }) (mutated bool) {
			s.ID = 12345
			return true
		})

		sub.OutputValue(state, func(s *struct{ ID int }) (mutated bool) {
			s.ID = 54321
			return true
		})

		combined, _, err := state.Serialize()
		assert.That(t, err, should.ErrLike(nil))
		assert.That(t, combined, should.Match(mustStruct(map[string]any{
			"ID": 12345,
			"sub": map[string]any{
				"ID": 54321,
			},
		})))
	})
}

func TestRegister_Errors(t *testing.T) {
	t.Parallel()

	t.Run(`finalized registry`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}
		_, err := r.Instantiate()
		assert.That(t, err, should.ErrLike(nil))

		assert.That(t, func() {
			MustRegister[*struct{}](&r, "")
		}, should.PanicLikeString("already finalized"))
	})

	t.Run(`input-only and output-only`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}

		assert.That(t, func() {
			MustRegister[*struct{}](&r, "", OptInputOnly(), OptOutputOnly())
		}, should.PanicLikeString("cannot both be specified"))
	})

	t.Run(`duplicate registration`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}
		MustRegister[*struct{}](&r, "")

		assert.That(t, func() {
			MustRegister[*struct{}](&r, "")
		}, should.PanicLikeString("already registered"))
	})

	t.Run(`overlapping registration`, func(t *testing.T) {
		t.Parallel()

		t.Run(`top-level -> sub`, func(t *testing.T) {
			t.Parallel()

			r := Registry{}
			MustRegister[*buildbucketpb.Build](&r, "")
			assert.That(t, func() {
				MustRegister[*buildbucketpb.Build](&r, "id")
			}, should.PanicLikeString(`cannot register namespace "id"`))
		})

		t.Run(`sub -> top-level`, func(t *testing.T) {
			t.Parallel()

			r := Registry{}
			MustRegister[*buildbucketpb.Build](&r, "id")
			assert.That(t, func() {
				MustRegister[*buildbucketpb.Build](&r, "")
			}, should.PanicLikeString(`cannot register top-level property namespace`))
		})
	})

	t.Run(`non-pointer struct`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}
		assert.That(t, func() {
			MustRegister[struct{ ID int }](&r, "")
		}, should.PanicLikeString("non-struct-pointer"))
	})
}

func TestTopLevelGeneric(t *testing.T) {
	t.Parallel()

	t.Run(`*Struct`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}

		top := MustRegister[*structpb.Struct](&r, "")
		mid := MustRegister[*structpb.Struct](&r, "something")

		state, err := r.Instantiate(InstOptInitialState(mustStruct(map[string]any{
			"random": "junk",
			"something": map[string]any{
				"a":    100,
				"cool": "stuff",
			},
			"other": 20,
		})))
		assert.That(t, err, should.ErrLike(nil))

		assert.That(t, top.InputValue(state), should.Match(mustStruct(map[string]any{
			"random": "junk",
			"other":  20,
		})))
		assert.That(t, mid.InputValue(state), should.Match(mustStruct(map[string]any{
			"a":    100,
			"cool": "stuff",
		})))
	})

	t.Run(`map`, func(t *testing.T) {
		t.Parallel()

		r := Registry{}

		top := MustRegister[map[string]any](&r, "")
		mid := MustRegister[map[string]any](&r, "something", OptJSONUseNumber())

		state, err := r.Instantiate(InstOptInitialState(mustStruct(map[string]any{
			"random": "junk",
			"something": map[string]any{
				"a":    100,
				"cool": "stuff",
			},
			"other": 20,
		})))
		assert.That(t, err, should.ErrLike(nil))

		assert.That(t, top.InputValue(state), should.Match(map[string]any{
			"random": "junk",
			"other":  20.,
		}))
		assert.That(t, mid.InputValue(state), should.Match(map[string]any{
			"a":    json.Number("100"),
			"cool": "stuff",
		}))
	})
}
