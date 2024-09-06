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
	"sync"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"

	"go.chromium.org/luci/common/errors"
)

// TODO - implement more direct encode/decode routines

// propertyState implements shared logic between propertyStateStruct and
// propertyStateProto.
type propertyState struct {
	mu sync.Mutex

	// data is the non-nil proto.Message or *struct for this property state.
	data   any
	toJSON func(source any) []byte
	cached *structpb.Struct
}

func (pstate *propertyState) toStruct() *structpb.Struct {
	pstate.mu.Lock()
	defer pstate.mu.Unlock()

	if pstate.cached != nil {
		return pstate.cached
	}

	ret := &structpb.Struct{}
	if err := protojson.Unmarshal(pstate.toJSON(pstate.data), ret); err != nil {
		panic(err)
	}

	pstate.cached = ret

	return ret
}

func (pstate *propertyState) interact(s *State, cb func(dat any) bool) {
	pstate.mu.Lock()
	defer pstate.mu.Unlock()
	if mutated := cb(pstate.data); mutated {
		pstate.cached = nil
		vers := s.version.Add(1)
		for _, fn := range s.notifyFuncs {
			fn(vers)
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

var (
	errOutputOnly = errors.New("output-only registration")
	errInputOnly  = errors.New("input-only registration")
)

type registeredProperty struct {
	registry  *Registry
	namespace string
}

func (rp registeredProperty) inputValue(s *State) (any, error) {
	if s == nil {
		return nil, nil
	}

	mustMatchRegistry(rp.registry, s.registry)
	ret, ok := s.initialData[rp.namespace]
	if !ok {
		return nil, errOutputOnly
	}

	return ret, nil
}

func (rp registeredProperty) outputValue(s *State, cb func(any) (mutated bool)) error {
	mustMatchRegistry(rp.registry, s.registry)
	istate, ok := s.outputState[rp.namespace]
	if !ok {
		return errInputOnly
	}

	istate.interact(s, cb)
	return nil
}

// RegisteredProperty is the typesafe interface to read the input value of
// a property, as well as mutate the output value of a property.
//
// Obtain this via RegisterProto or RegisterStruct.
type RegisteredProperty[T any] struct {
	registeredProperty
}

// InputValue returns the initial value for this registered proto from the
// State.
//
// If the input did not contain a value for this property, this will return
// `nil`.
//
// This will always return the same value - you MUST NOT mutate `M`. If you
// need to do so, make a copy of it (e.g. with proto.Clone).
//
// This will panic if this RegisteredProperty is for an output-only
// registration.
func (rp RegisteredProperty[T]) InputValue(s *State) T {
	dat, err := rp.inputValue(s)
	if err != nil {
		panic(fmt.Errorf("RegisteredProperty[%T](%q): %w", *new(T), rp.namespace, err))
	}
	return dat.(T)
}

// InputValueCtx is the same as InputValue, but retrieves the State from
// `ctx`.
func (rp RegisteredProperty[T]) InputValueCtx(ctx context.Context) T {
	return rp.InputValue(GetState(ctx))
}

// OutputValue calls `cb` under a Mutex with the current value of this
// property.
//
// NOTE: The initial value of the output property is always an empty
// message/struct.
//
// This callback may observe the current value and optionally modify it. If
// the callback modifies the value, it must return `mutated=true`. If the
// value is mutated, this will trigger any `notify` callbacks associated with
// *State.
//
// If you need to carry any portion of T outside of the callback, clone this
// inside of `cb` (e.g. with proto.Clone for protos, or other mechanisms for
// ad-hoc structs). Failure to do this will result in data races which `go
// test -race` may, or may not, reveal.
//
// This will panic if this RegisteredProperty is for an input-only
// registration.
func (rp RegisteredProperty[T]) OutputValue(s *State, cb func(T) (mutated bool)) {
	if err := rp.outputValue(s, func(a any) bool { return cb(a.(T)) }); err != nil {
		panic(fmt.Errorf("RegisteredProperty[%T](%q): %w", *new(T), rp.namespace, err))
	}
}

// OutputValueCtx is the same as OutputValue, but retrieves the State from
// `ctx`.
func (rp RegisteredProperty[T]) OutputValueCtx(ctx context.Context, cb func(T) (mutated bool)) {
	rp.OutputValue(GetState(ctx), cb)
}
