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
	"fmt"
	"sync"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"

	"go.chromium.org/luci/common/errors"
)

// codec is either propertyStateStruct or propertyStateProto - these objects
// contain the current state of the namespace they own (e.g. either a *struct or
// a proto.Message).
type codec interface {
	fromStruct(s *structpb.Struct) error
	toStruct() *structpb.Struct
}

// TODO - implement more direct encode/decode routines

// propertyState implements shared logic between propertyStateStruct and
// propertyStateProto.
type propertyState struct {
	mu     sync.Mutex
	cached *structpb.Struct
}

func (state *propertyState) fromStruct(s *structpb.Struct, cb func(jsonBlob []byte) error) error {
	state.mu.Lock()
	defer state.mu.Unlock()

	jsonBlob, err := protojson.Marshal(s)
	if err != nil {
		return errors.Annotate(err, "propertyStateStruct.fromStruct").Err()
	}
	return cb(jsonBlob)
}

func (state *propertyState) toStruct(jsonBlob func() []byte) *structpb.Struct {
	state.mu.Lock()
	defer state.mu.Unlock()

	if state.cached != nil {
		return state.cached
	}

	ret := &structpb.Struct{}
	if err := protojson.Unmarshal(jsonBlob(), ret); err != nil {
		panic(err)
	}

	state.cached = ret

	return ret
}

func (state *propertyState) interact(cb func() bool, notify func()) {
	state.mu.Lock()
	defer state.mu.Unlock()
	if mutated := cb(); mutated {
		state.cached = nil
		if notify != nil {
			notify()
		}
	}
}

func mustMatchRegistry(r1, r2 *Registry) {
	if r1 == nil {
		panic(fmt.Sprintf("properties - Using uninitialize Registered property (use Register{Proto,Struct})."))
	}
	if r1 != r2 {
		panic(fmt.Sprintf("properties - Using Registered property on wrong properties.Registry."))
	}
}
