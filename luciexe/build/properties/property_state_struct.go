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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"go.chromium.org/luci/common/errors"

	"google.golang.org/protobuf/types/known/structpb"
)

type propertyStateStruct struct {
	propertyState

	// data is *struct
	data          any
	unknownFields unknownFieldSetting
}

func (state *propertyStateStruct) fromStruct(s *structpb.Struct) error {
	return state.propertyState.fromStruct(s, func(jsonBlob []byte) error {
		dec := json.NewDecoder(bytes.NewReader(jsonBlob))
		dec.UseNumber()
		if state.unknownFields == rejectUnknownFields {
			dec.DisallowUnknownFields()
		}
		return errors.Annotate(dec.Decode(state.data), "propertyStateStruct.fromStruct").Err()
	})
}

func (state *propertyStateStruct) toStruct() *structpb.Struct {
	return state.propertyState.toStruct(func() []byte {
		buf := &bytes.Buffer{}
		enc := json.NewEncoder(buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(state.data); err != nil {
			panic(err)
		}
		return buf.Bytes()
	})
}

func (state *propertyStateStruct) hasField(name string) bool {
	typ := reflect.TypeOf(state.data).Elem()
	_, ok := typ.FieldByName(name)
	return ok
}

type RegisteredStruct[S any] struct {
	registry  *Registry
	namespace string
}

func (r *RegisteredStruct[S]) InputValue(s *State) S {
	mustMatchRegistry(r.registry, s.registry)
	istate, ok := s.initialState[r.namespace].(*propertyStateStruct)
	if !ok {
		panic(fmt.Sprintf("RegisteredStruct[%T](%q) - Output-only registration.", *new(S), r.namespace))
	}

	var ret S
	istate.interact(func() bool {
		ret = istate.data.(S)
		return false
	}, s.notify)

	return ret
}

func (r *RegisteredStruct[S]) InputValueCtx(ctx context.Context) S {
	return r.InputValue(GetState(ctx))
}

func (r *RegisteredStruct[S]) MutateOutput(s *State, cb func(S) (mutated bool)) {
	mustMatchRegistry(r.registry, s.registry)
	istate, ok := s.outputState[r.namespace].(*propertyStateStruct)
	if !ok {
		panic(fmt.Sprintf("RegisteredStruct[%T](%q) - Input-only registration.", *new(S), r.namespace))
	}

	istate.interact(func() bool {
		return cb(istate.data.(S))
	}, s.notify)
}

func (r *RegisteredStruct[S]) MutateOutputCtx(ctx context.Context, cb func(S) (mutated bool)) {
	r.MutateOutput(GetState(ctx), cb)
}
