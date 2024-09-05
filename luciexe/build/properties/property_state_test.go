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
	"context"
	"testing"

	"google.golang.org/protobuf/types/known/structpb"

	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func mustStruct(d map[string]any) *structpb.Struct {
	ret, err := structpb.NewStruct(d)
	if err != nil {
		panic(err)
	}
	return ret
}

func TestPropertyStateProto(t *testing.T) {
	t.Parallel()

	t.Run(`internal`, func(t *testing.T) {
		t.Parallel()

		t.Run(`fromStruct`, func(t *testing.T) {
			t.Parallel()

			t.Run(`IgnoreUnknownFields`, func(t *testing.T) {
				psp := &propertyStateProto{
					data:          &buildbucketpb.Build{},
					unknownFields: ignoreUnknownFields,
				}

				assert.That(t, psp.fromStruct(mustStruct(map[string]any{
					"id": "12345",
					"builderInfo": map[string]any{
						"description": "this is a test",
					},
					// extraField is ignored
					"extraField": []any{1, 2, 3},
					// canceled_by is using proto name syntax
					"canceled_by": "example user",
				})), should.ErrLike(nil))

				assert.Loosely(t, psp.data, should.Match(&buildbucketpb.Build{
					Id: 12345,
					BuilderInfo: &buildbucketpb.Build_BuilderInfo{
						Description: "this is a test",
					},
					CanceledBy: "example user",
				}))
			})

			t.Run(`RejectUnknownFields`, func(t *testing.T) {
				psp := &propertyStateProto{
					data:          &buildbucketpb.Build{},
					unknownFields: rejectUnknownFields,
				}

				assert.That(t, psp.fromStruct(mustStruct(map[string]any{
					"id": "12345",
					"builderInfo": map[string]any{
						"description": "this is a test",
					},
					// extraField is ignored
					"extraField": []any{1, 2, 3},
					// canceled_by is using proto name syntax
					"canceled_by": "example user",
				})), should.ErrLike(`unknown field "extraField"`))
				assert.Loosely(t, psp.data, should.Match(&buildbucketpb.Build{}))
			})
		})

		t.Run(`toStruct`, func(t *testing.T) {
			t.Parallel()

			t.Run(`regular names`, func(t *testing.T) {
				t.Parallel()

				psp := &propertyStateProto{
					data: &buildbucketpb.Build{
						Id: 12345,
						BuilderInfo: &buildbucketpb.Build_BuilderInfo{
							Description: "this is a test",
						},
						CanceledBy: "example user",
					},
					useJSONNames: true,
				}

				assert.That(t, psp.toStruct(), should.Match(mustStruct(map[string]any{
					"id": "12345",
					"builderInfo": map[string]any{
						"description": "this is a test",
					},
					"canceledBy": "example user",
				})))
			})

			t.Run(`proto names`, func(t *testing.T) {
				t.Parallel()

				psp := &propertyStateProto{
					data: &buildbucketpb.Build{
						Id: 12345,
						BuilderInfo: &buildbucketpb.Build_BuilderInfo{
							Description: "this is a test",
						},
						CanceledBy: "example user",
					},
					useJSONNames: false,
				}

				assert.That(t, psp.toStruct(), should.Match(mustStruct(map[string]any{
					"id": "12345",
					"builder_info": map[string]any{
						"description": "this is a test",
					},
					"canceled_by": "example user",
				})))
			})
		})
	})
}

func TestRegisteredProto(t *testing.T) {
	t.Parallel()

	r := Registry{}
	rp := MustRegisterProto[*buildbucketpb.Build](&r, "")

	t.Run(`Initial`, func(t *testing.T) {
		t.Parallel()

		s, err := r.Instantiate(InstOptInitialState(mustStruct(map[string]any{
			"id": 12345,
		})))
		assert.That(t, err, should.ErrLike(nil))
		assert.That(t, rp.InputValue(s), should.Match(&buildbucketpb.Build{Id: 12345}))
	})

	t.Run(`InitialCtx`, func(t *testing.T) {
		t.Parallel()

		s, err := r.Instantiate(InstOptInitialState(mustStruct(map[string]any{
			"id": 12345,
		})))
		assert.That(t, err, should.ErrLike(nil))

		ctx, err := s.SetInContext(context.Background())
		assert.That(t, err, should.ErrLike(nil))

		assert.That(t, rp.InputValueCtx(ctx), should.Match(&buildbucketpb.Build{Id: 12345}))
	})

	t.Run(`Interact`, func(t *testing.T) {
		t.Parallel()

		s, err := r.Instantiate()

		assert.That(t, err, should.ErrLike(nil))

		rp.MutateOutput(s, func(b *buildbucketpb.Build) (mutated bool) {
			assert.That(t, b.Id, should.Equal[int64](0))
			return false
		})

		rp.MutateOutput(s, func(b *buildbucketpb.Build) (mutated bool) {
			b.Id = 12345
			return true
		})

		rp.MutateOutput(s, func(b *buildbucketpb.Build) (mutated bool) {
			assert.That(t, b.Id, should.Equal[int64](12345))
			return false
		})
	})

	t.Run(`InteractCtx`, func(t *testing.T) {
		t.Parallel()

		s, err := r.Instantiate()
		assert.That(t, err, should.ErrLike(nil))

		ctx, err := s.SetInContext(context.Background())
		assert.That(t, err, should.ErrLike(nil))

		rp.MutateOutputCtx(ctx, func(b *buildbucketpb.Build) (mutated bool) {
			assert.That(t, b.Id, should.Equal[int64](0))
			return false
		})

		rp.MutateOutputCtx(ctx, func(b *buildbucketpb.Build) (mutated bool) {
			b.Id = 12345
			return true
		})

		rp.MutateOutputCtx(ctx, func(b *buildbucketpb.Build) (mutated bool) {
			assert.That(t, b.Id, should.Equal[int64](12345))
			return false
		})
	})
}

func TestRegisteredStruct(t *testing.T) {
	t.Parallel()

	r := Registry{}

	type myCustomStruct struct {
		Field int
	}

	rp := MustRegisterStruct[*myCustomStruct](&r, "")

	t.Run(`Initial`, func(t *testing.T) {
		t.Parallel()

		s, err := r.Instantiate(InstOptInitialState(mustStruct(map[string]any{
			"Field": 12345,
		})))
		assert.That(t, err, should.ErrLike(nil))
		assert.That(t, rp.InputValue(s), should.Match(&myCustomStruct{Field: 12345}))
	})

	t.Run(`InitialCtx`, func(t *testing.T) {
		t.Parallel()

		s, err := r.Instantiate(InstOptInitialState(mustStruct(map[string]any{
			"Field": 12345,
		})))
		assert.That(t, err, should.ErrLike(nil))

		ctx, err := s.SetInContext(context.Background())
		assert.That(t, err, should.ErrLike(nil))

		assert.That(t, rp.InputValueCtx(ctx), should.Match(&myCustomStruct{Field: 12345}))
	})

	t.Run(`MutateOutput`, func(t *testing.T) {
		t.Parallel()

		s, err := r.Instantiate()

		assert.That(t, err, should.ErrLike(nil))

		rp.MutateOutput(s, func(b *myCustomStruct) (mutated bool) {
			assert.That(t, b.Field, should.Equal(0))
			return false
		})

		rp.MutateOutput(s, func(b *myCustomStruct) (mutated bool) {
			b.Field = 12345
			return true
		})

		rp.MutateOutput(s, func(b *myCustomStruct) (mutated bool) {
			assert.That(t, b.Field, should.Equal(12345))
			return false
		})
	})

	t.Run(`MutateOutputCtx`, func(t *testing.T) {
		t.Parallel()

		s, err := r.Instantiate()
		assert.That(t, err, should.ErrLike(nil))

		ctx, err := s.SetInContext(context.Background())
		assert.That(t, err, should.ErrLike(nil))

		rp.MutateOutputCtx(ctx, func(b *myCustomStruct) (mutated bool) {
			assert.That(t, b.Field, should.Equal(0))
			return false
		})

		rp.MutateOutputCtx(ctx, func(b *myCustomStruct) (mutated bool) {
			b.Field = 12345
			return true
		})

		rp.MutateOutputCtx(ctx, func(b *myCustomStruct) (mutated bool) {
			assert.That(t, b.Field, should.Equal(12345))
			return false
		})
	})
}
