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
	"sync/atomic"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"go.chromium.org/luci/common/errors"
)

// State holds initial and current states for all the namespaces in a given
// Registry.
//
// There can be multiple State objects for the same Registry, and all
// RegisteredStruct and RegisteredProto objects from this Registry will work
// with any State from that Registry.
type State struct {
	registry *Registry

	initialState map[string]codec
	outputState  map[string]codec

	version atomic.Int64
	notify  func()
}

var ctxKey = "holds a *State"

// SetInContext installs the State into context, returning an error if `ctx` already
// includes a State.
func (s *State) SetInContext(ctx context.Context) (context.Context, error) {
	if s == nil {
		return ctx, nil
	}

	cur := GetState(ctx)
	if cur != nil {
		return ctx, errors.New("properties.SetState: context already has State.")
	}

	return context.WithValue(ctx, &ctxKey, s), nil
}

// GetState retrieves the State from the context.
//
// If no State is in the context, returns `nil`.
func GetState(ctx context.Context) *State {
	ret, _ := ctx.Value(&ctxKey).(*State)
	return ret
}

// Serialize serializes the entire State to a single Struct
// well-known-type. This also returns a version number which is <= to the actual
// version number of the returned Struct. You can safely compare this version
// number to the one emitted by `notify` to discard notify events which are less
// than or equal to this number.
//
// The returned Struct is fully cloned and can be read or written as you need.
//
// Namespaces with no data (i.e. would be `{}`) are omitted.
//
// To get this into JSON form, just use protojson.Marshal.
func (s *State) Serialize() (*structpb.Struct, int64) {
	// Load the version - if any notify events happen between now and when we
	// finish Serialize, it's possible that the caller will have to call
	// Serialize again to settle.
	vers := s.version.Load()

	var ret *structpb.Struct
	if codec := s.outputState[""]; codec != nil {
		ret = proto.Clone(codec.toStruct()).(*structpb.Struct)
	} else {
		ret = &structpb.Struct{Fields: make(map[string]*structpb.Value, len(s.outputState))}
	}

	for k, codec := range s.outputState {
		if k == "" {
			continue
		}
		st := codec.toStruct()
		if len(st.GetFields()) == 0 {
			continue
		}
		ret.Fields[k] = structpb.NewStructValue(proto.Clone(st).(*structpb.Struct))
	}
	return ret, vers
}

func (s *State) parseInitialState(in *structpb.Struct, leftoverFields unknownFieldSetting) error {
	if in == nil || len(s.registry.input) == 0 {
		return nil
	}

	s.initialState = make(map[string]codec, len(s.registry.input))

	for namespace, reg := range s.registry.input {
		s.initialState[namespace] = reg.makeCodec()
	}

	myStruct := &structpb.Struct{Fields: make(map[string]*structpb.Value, len(in.Fields))}
	for k, v := range in.Fields {
		myStruct.Fields[k] = v
	}

	for k, reg := range s.initialState {
		val, ok := myStruct.Fields[k]
		if !ok {
			continue
		}
		delete(myStruct.Fields, k)

		if sval := val.GetStructValue(); sval != nil {
			if err := reg.fromStruct(sval); err != nil {
				return errors.Annotate(err, "properties.ParseStruct[%q]", k).Err()
			}
		} else {
			return errors.Reason(
				"properties.parseInitialState[%q] - input is not Struct (got %T)", k, val.GetKind()).Err()
		}
	}

	if topLevel := s.initialState[""]; topLevel != nil {
		if err := topLevel.fromStruct(myStruct); err != nil {
			return errors.Annotate(err, "properties.ParseStruct[top-level]").Err()
		}
	} else if leftoverFields == ignoreUnknownFields {
		// ignore
	} else if leftover := len(myStruct.Fields); leftover > 0 {
		return errors.Reason(
			"properties.ParseStruct - %d top level properties and no top-level group registered",
			leftover).Err()
	}

	return nil
}
