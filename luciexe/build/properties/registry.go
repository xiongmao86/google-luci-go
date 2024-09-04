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
	"reflect"
	"runtime"
	"strings"
	"sync"

	structpb "github.com/golang/protobuf/ptypes/struct"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/data/stringset"
)

// UnknownFieldSetting allows you to select the behavior of registered
// namespaces when they encounter unknown fields while parsing the initial
// state.
type UnknownFieldSetting int

const (
	// IgnoreUnknownFields will cause the initial state to ignore any fields which
	// aren't known by the Go struct or proto Message.
	//
	// This is the recommended value, as it helps ease migrations when adding new
	// fields.
	IgnoreUnknownFields UnknownFieldSetting = iota

	// RejectUnknownFields will cause the initial state to error out if it's asked
	// to parse any fields which aren't known by the Go struct or proto Message.
	RejectUnknownFields
)

func (u UnknownFieldSetting) assert() {
	switch u {
	case IgnoreUnknownFields, RejectUnknownFields:
	default:
		panic(fmt.Sprintf("Unknown value of UnknownFieldSetting - %d", u))
	}
}

type registration struct {
	makeCodec func() codec

	hasField func(fieldName string) bool

	file string
	line int
}

// Registry contains a mapping for all known property namespaces.
//
// You can add to this registry with MustRegisterStruct and MustRegisterProto.
type Registry struct {
	mu sync.Mutex

	final bool

	// The key indicates the top-level JSON property.
	//
	// The key "" indicates the codec for the overall message.
	//
	// The value is a function which can construct an empty *struct or
	// proto.Message.
	registered map[string]registration
}

// Instantiate generates a new empty State from this Registry.
//
// This will finalize the registry, preventing any new registrations.
//
// The `notify` function, if non-nil, will be called once any time any property
// namespace is mutated. It will be called with a monotonically increasing
// version number, which can be used to discard previous events.
func (r *Registry) Instantiate(notify func(int64)) *State {
	r.mu.Lock()
	r.final = true
	r.mu.Unlock()

	s := &State{
		registry: r,
		state:    make(map[string]codec, len(r.registered)),
	}

	if notify != nil {
		s.notify = func() {
			notify(s.version.Add(1))
		}
	}

	for namespace, reg := range r.registered {
		s.state[namespace] = reg.makeCodec()
	}

	return s
}

// Instantiate generates a new empty State from this Registry, and then sets the
// initial state based on the contents of `initial`.
//
// This will finalize the registry, preventing any new registrations.
func (r *Registry) InstantiateWithInitial(notify func(int64), initial *structpb.Struct, ignoreLeftover bool) (*State, error) {
	ret := r.Instantiate(notify)
	err := ret.parseInitialState(initial, ignoreLeftover)
	return ret, err
}

func (r *Registry) register(skipFrames int, namespace string, cb func() codec, hasField func(string) bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.final {
		panic("Registry is already finalized.")
	}

	if r.registered == nil {
		r.registered = map[string]registration{}
	}

	if cur, ok := r.registered[namespace]; !ok {
		panic(fmt.Sprintf("Registry.register: Namespace %q was already registered at %s:%d",
			namespace, cur.file, cur.line))
	}

	// Check to see if any existing registrations conflict with the new
	// registration.
	if namespace == "" {
		// Registering top-level namespace? Check all other registrations.
		for ns, reg := range r.registered {
			if hasField(ns) {
				panic(fmt.Sprintf(
					"Registry.register: cannot register top-level property namespace - existing entry for %q registered at %s:%d",
					ns, reg.file, reg.line))
			}
		}
	} else {
		// Registering non-top-level? Check to see if there is a top-level namespace,
		// and if so, does it have the namespace we are trying to register.
		if topLevel, hasTopLevel := r.registered[""]; hasTopLevel {
			if topLevel.hasField(namespace) {
				panic(fmt.Sprintf(
					"Registry.register: cannot register namespace %q - top-level property namespace registered at %s:%d has conflicting field",
					namespace, topLevel.file, topLevel.line))
			}
		}
	}

	_, file, line, ok := runtime.Caller(1 + skipFrames)
	if !ok {
		file = "UNKNOWN"
		line = 0
	}
	r.registered[namespace] = registration{cb, hasField, file, line}
}

// MustRegisterProto adds a proto message as the type for the given namespace.
//
// S must be a pointer to a struct type, e.g. `MustRegisterProto[*MyMessage]`
// and will be encoded/decoded with "protojson".
//
// If namespace is "", this will be the property namespace for the 'top level'
// property message.
//
// When parsing input properties, unknown fields will be handled according to
// `unknownFields`.
//
// This panics under the following conditions:
//   - unknownFields is an invalid value
//   - `namespace` has already been registered
//   - namespace is "" and S contains fields which overlap with other registered
//     namespaces.
//   - namespace is not "" and S contains fields which overlap with the
//     registered top-level namespace.
//   - the Registry is already finalized.
//
// Returns a RegisteredProto which can be used to access this namespace in
// a State generated from this Registry (and ONLY from this Registry).
func MustRegisterProto[M proto.Message](r *Registry, skipFrames int, namespace string, unknownFields UnknownFieldSetting, useProtoNames bool) *RegisteredProto[M] {
	unknownFields.assert()

	var forDesc M
	fields := forDesc.ProtoReflect().Descriptor().Fields()

	var fieldNameCache stringset.Set

	r.register(skipFrames, namespace, func() codec {
		var data M
		return &propertyStateProto{data: data, unknownFields: unknownFields, useProtoNames: useProtoNames}
	}, func(fieldName string) bool {
		if fieldNameCache == nil {
			fieldNameCache = stringset.New(fields.Len())
			for i := 0; i < fields.Len(); i++ {
				f := fields.Get(i)
				if useProtoNames {
					fieldNameCache.Add(f.TextName())
				} else {
					fieldNameCache.Add(f.JSONName())
				}
			}
		}

		return fieldNameCache.Has(fieldName)
	})
	return &RegisteredProto[M]{r, namespace}
}

// MustRegisterStruct adds a Go struct as the type for the given namespace.
//
// S must be a pointer to a struct type, e.g. `MustRegisterStruct[*MyStruct]`
// and will be encoded/decoded with "encoding/json".
//
// If namespace is "", this will be the property namespace for the 'top level'
// property message.
//
// When parsing input properties, unknown fields will be handled according to
// `unknownFields`.
//
// This panics under the following conditions:
//   - unknownFields is an invalid value
//   - S is a non-pointer-to-struct type
//   - S implements `proto.Message` (use MustRegisterProto instead)
//   - `namespace` has already been registered
//   - namespace is "" and S contains fields which overlap with other registered
//     namespaces.
//   - namespace is not "" and S contains fields which overlap with the
//     registered top-level namespace.
//   - the Registry is already finalized.
//
// Returns a RegisteredStruct which can be used to access this namespace in
// a State generated from this Registry (and ONLY from this Registry).
func MustRegisterStruct[S any](r *Registry, skipFrames int, namespace string, unknownFields UnknownFieldSetting) *RegisteredStruct[S] {
	unknownFields.assert()

	typ := reflect.TypeFor[S]()
	if typ.Kind() != reflect.Pointer || typ.Elem().Kind() != reflect.Struct {
		panic(fmt.Sprintf("properties.MustRegisterStruct[%s] used with non-struct-pointer type.", typ))
	}
	if typ.Implements(reflect.TypeFor[proto.Message]()) {
		panic(fmt.Sprintf("properties.MustRegisterStruct[%s] used with proto.Message type (use MustRegisterProto).", typ))
	}
	el := typ.Elem()

	var fieldNameCache stringset.Set

	r.register(skipFrames, namespace, func() codec {
		var data S
		return &propertyStateStruct{data: data, unknownFields: unknownFields}
	}, func(fieldName string) bool {
		if fieldNameCache == nil {
			vfields := reflect.VisibleFields(el)
			fieldNameCache = stringset.New(len(vfields))
			for _, field := range vfields {
				// by default, use the field's name
				name := field.Name
				hasExplicitName := false

				if jtag := field.Tag.Get("json"); jtag != "" {
					if jtag == "-" {
						// user specifically asked to ignore this field
						continue
					}

					jname := strings.Split(jtag, ",")[0]
					if jname != "" {
						name = jname
						hasExplicitName = true
					}
				}
				if !hasExplicitName && field.Anonymous {
					// this field is an anonymous embed without an explicit name - the
					// actual contents will show up elsewhere in vfields.
					continue
				}

				fieldNameCache.Add(name)
			}
		}

		return fieldNameCache.Has(fieldName)
	})
	return &RegisteredStruct[S]{r, namespace}
}
