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
	"reflect"

	"go.chromium.org/luci/common/errors"
)

// registeredProperty is the non-generic implementation of RegisteredProperty.
type registeredProperty struct {
	registry  *Registry
	namespace string
	inTIsMap  bool
}

func mustMatchRegistry(r1, r2 *Registry) error {
	if r1 == nil {
		return errors.New("properties - Using uninitialized RegisteredProperty (use properties.Register()).")
	}
	if r1 != r2 {
		return errors.New("properties - Using Registered property on wrong properties.Registry.")
	}
	return nil
}

func (rp registeredProperty) inputValue(s *State) (ret any, nilState bool, err error) {
	if s == nil {
		return nil, true, nil
	}

	if err := mustMatchRegistry(rp.registry, s.registry); err != nil {
		return nil, false, err
	}

	ret = s.initialData[rp.namespace]

	if rp.inTIsMap {
		ret = reflect.ValueOf(ret).Elem().Interface()
	}

	return ret, false, nil
}

func (rp registeredProperty) outputValue(s *State, cb func(any) (mutated bool)) (nilState bool, err error) {
	if s == nil {
		return true, nil
	}

	if err := mustMatchRegistry(rp.registry, s.registry); err != nil {
		return false, err
	}

	s.outputState[rp.namespace].interact(s, cb)
	return false, nil
}

// RegisteredPropertyIn is the typesafe interface to read the input value of
// a property.
//
// Obtain this via Register.
type RegisteredPropertyIn[InT any] struct {
	registeredProperty
}

// InputValue returns the initial value for this registered proto from the
// State.
//
// If the input did not contain a value for this property, this will return
// `nil`.
//
// This will always return the same value - you MUST NOT mutate `T`. If you
// need to do so, make a copy of it (e.g. with proto.Clone) and then modify the
// copy.
//
// This will panic if:
//   - This RegisteredProperty is uninitialized (i.e. constructed without
//     calling Register).
//   - This RegisteredProperty is for an output-only registration.
//   - This RegisteredProperty is registered with a different Registry from `s`.
func (rp RegisteredPropertyIn[InT]) InputValue(s *State) InT {
	dat, nilState, err := rp.inputValue(s)
	if nilState {
		var ret InT
		return ret
	}
	if err != nil {
		panic(fmt.Errorf("RegisteredProperty[in:%T](%q): %w", *new(InT), rp.namespace, err))
	}
	return dat.(InT)
}

// InputValueCtx is the same as InputValue, but retrieves the State from
// `ctx`.
func (rp RegisteredPropertyIn[InT]) InputValueCtx(ctx context.Context) InT {
	return rp.InputValue(GetState(ctx))
}

// RegisteredPropertyOut is the typesafe interface to mutate the output value of
// a property.
//
// Obtain this via Register.
type RegisteredPropertyOut[OutT any] struct {
	registeredProperty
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
// This will panic if:
//   - This RegisteredProperty is uninitialized (i.e. constructed without
//     calling Register).
//   - This RegisteredProperty is registered with a different Registry from `s`.
//   - State is nil.
//   - This RegisteredProperty is for an input-only registration.
func (rp RegisteredPropertyOut[OutT]) OutputValue(s *State, cb func(OutT) (mutated bool)) {
	nilState, err := rp.outputValue(s, func(a any) bool { return cb(a.(OutT)) })
	if nilState {
		panic(fmt.Errorf("RegisteredProperty[out:%T](%q): State is nil", *new(OutT), rp.namespace))
	}
	if err != nil {
		panic(fmt.Errorf("RegisteredProperty[out:%T](%q): %w", *new(OutT), rp.namespace, err))
	}
}

// OutputValueCtx is the same as OutputValue, but retrieves the State from
// `ctx`.
func (rp RegisteredPropertyOut[OutT]) OutputValueCtx(ctx context.Context, cb func(OutT) (mutated bool)) {
	rp.OutputValue(GetState(ctx), cb)
}

// RegisteredProperty is the typesafe interface to read the input value of
// a property, as well as mutate the output value of a property.
//
// Obtain this via Register.
type RegisteredProperty[InT, OutT any] struct {
	RegisteredPropertyIn[InT]
	RegisteredPropertyOut[OutT]
}
