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
	"fmt"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"go.chromium.org/luci/common/errors"
)

type propertyStateProto struct {
	propertyState

	data          proto.Message
	unknownFields unknownFieldSetting
	useJSONNames  bool
}

func (state *propertyStateProto) fromStruct(s *structpb.Struct) error {
	return state.propertyState.fromStruct(s, func(jsonBlob []byte) error {
		opt := protojson.UnmarshalOptions{
			DiscardUnknown: state.unknownFields == ignoreUnknownFields,
		}
		target := state.data.ProtoReflect().New().Interface()
		err := errors.Annotate(
			opt.Unmarshal(jsonBlob, target), "propertyStateProto.fromStruct").Err()
		if err != nil {
			return err
		}
		state.data = target
		return err
	})
}

func (state *propertyStateProto) toStruct() *structpb.Struct {
	return state.propertyState.toStruct(func() []byte {
		ret, err := protojson.MarshalOptions{
			UseProtoNames: !state.useJSONNames,
		}.Marshal(state.data)
		if err != nil {
			panic(err)
		}
		return ret
	})
}

type RegisteredProto[M proto.Message] struct {
	registry  *Registry
	namespace string
}

func (r *RegisteredProto[M]) InputValue(s *State) M {
	mustMatchRegistry(r.registry, s.registry)
	istate, ok := s.initialState[r.namespace].(*propertyStateProto)
	if !ok {
		panic(fmt.Sprintf("RegisteredProto[%T](%q) - Output-only registration.", *new(M), r.namespace))
	}

	var ret M
	istate.interact(func() bool {
		ret = istate.data.(M)
		return false
	}, s.notify)

	return ret
}

func (r *RegisteredProto[M]) InputValueCtx(ctx context.Context) M {
	return r.InputValue(GetState(ctx))
}

func (r *RegisteredProto[M]) MutateOutput(s *State, cb func(M) (mutated bool)) {
	mustMatchRegistry(r.registry, s.registry)
	istate, ok := s.outputState[r.namespace].(*propertyStateProto)
	if !ok {
		panic(fmt.Sprintf("RegisteredProto[%T](%q) - Input-only registration.", *new(M), r.namespace))
	}

	istate.interact(func() bool {
		return cb(istate.data.(M))
	}, s.notify)
}

func (r *RegisteredProto[M]) MutateOutputCtx(ctx context.Context, cb func(M) (mutated bool)) {
	r.MutateOutput(GetState(ctx), cb)
}
