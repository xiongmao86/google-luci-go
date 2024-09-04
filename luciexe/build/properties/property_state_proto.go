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

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"go.chromium.org/luci/common/errors"
)

type propertyStateProto struct {
	propertyState

	data          proto.Message
	unknownFields UnknownFieldSetting
	useProtoNames bool
}

func (state *propertyStateProto) fromStruct(s *structpb.Struct) error {
	return state.propertyState.fromStruct(s, func(jsonBlob []byte) error {
		opt := protojson.UnmarshalOptions{
			DiscardUnknown: state.unknownFields == IgnoreUnknownFields,
		}
		return errors.Annotate(
			opt.Unmarshal(jsonBlob, state.data), "propertyStateProto.fromStruct").Err()
	})
}

func (state *propertyStateProto) toStruct() *structpb.Struct {
	return state.propertyState.toStruct(func() []byte {
		ret, err := protojson.MarshalOptions{
			UseProtoNames: state.useProtoNames,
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

func (r *RegisteredProto[M]) Initial(s *State) M {
	mustMatchRegistry(r.registry, s.registry)
	istate := s.initialState[r.namespace].(*propertyStateProto)

	var ret M
	istate.interact(func() bool {
		ret = istate.data.(M)
		return false
	}, s.notify)

	return ret
}

func (r *RegisteredProto[M]) Interact(s *State, cb func(M) (mutated bool)) {
	mustMatchRegistry(r.registry, s.registry)
	istate := s.state[r.namespace].(*propertyStateProto)

	istate.interact(func() bool {
		return cb(istate.data.(M))
	}, s.notify)
}

func (r *RegisteredProto[M]) InteractCtx(ctx context.Context, cb func(M) (mutated bool)) {
	r.Interact(GetState(ctx), cb)
}
