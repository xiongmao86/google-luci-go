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
	"reflect"
	"runtime"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"go.chromium.org/luci/common/errors"
)

func (r *Registry) register(o registerOptions, namespace string, reg registration) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.final {
		return errors.New("Registry is already finalized.")
	}

	forMaps := make([]*map[string]registration, 0, 2)
	if !o.noInput {
		forMaps = append(forMaps, &r.input)
	}
	if !o.noOutput {
		forMaps = append(forMaps, &r.output)
	}

	if len(forMaps) == 0 {
		return errors.New("Registry.register: OptInputOnly and OptOutputOnly cannot both be specified.")
	}

	_, file, line, ok := runtime.Caller(2 + o.skipFrames)
	if !ok {
		file = "UNKNOWN"
		line = 0
	}
	reg.file, reg.line = file, line

	for _, m := range forMaps {
		if *m == nil {
			*m = map[string]registration{}
		}

		if cur, ok := (*m)[namespace]; ok {
			return errors.Reason("Registry.register: Namespace %q was already registered at %s:%d",
				namespace, cur.file, cur.line).Err()
		}

		// Check to see if any existing registrations conflict with the new
		// registration.
		if namespace == "" {
			// Registering top-level namespace? Check all other registrations.
			for ns, reg := range *m {
				if reg.visibleFields.Has(ns) {
					return errors.Reason(
						"Registry.register: cannot register top-level property namespace - existing entry for %q registered at %s:%d",
						ns, reg.file, reg.line).Err()
				}
			}
		} else {
			// Registering non-top-level? Check to see if there is a top-level namespace,
			// and if so, does it have the namespace we are trying to register.
			if topLevel, hasTopLevel := (*m)[""]; hasTopLevel {
				if topLevel.visibleFields.Has(namespace) {
					return errors.Reason(
						"Registry.register: cannot register namespace %q - top-level property namespace registered at %s:%d has conflicting field",
						namespace, topLevel.file, topLevel.line).Err()
				}
			}
		}
		(*m)[namespace] = reg
	}

	return nil
}

var (
	protoMessageType = reflect.TypeFor[proto.Message]()
	structPBType     = reflect.TypeFor[*structpb.Struct]()
)

// Register adds a proto or struct message as the type for the given namespace.
//
// S must be either:
//   - A pointer to a struct type (e.g. `Register[*MyStruct]`) - this will be
//     encoded with "encoding/json".
//   - A proto.Message (e.g. `Register[*MyProtoMessage]`) - this will be
//     encoded with "google.golang.org/protobuf/encoding/protojson".
//
// Using `*google.golang.org/protobuf/types/known/structpb.Struct` directly
// implements a pass-through encoding. This will allow you to register
// properties with ~zero overhead where you need to do something even more
// custom than using protojson or encoding/json. Note that working with Struct
// directly can be extremely annoying, so YMMV :).
//
// If namespace is "", this will be the property namespace for the 'top level'
// property message.
//
// When parsing input properties, unknown fields will be handled according to
// `unknownFields`.
//
// It is allowed to register different input and output types for the same
// namespace by using OptInputOnly() and OptOutputOnly() for two separate calls
// to Register.
//
// Returns a RegisteredProperty which can be used to access this namespace in
// a State generated from this Registry (and ONLY from this Registry).
func Register[T any](r *Registry, namespace string, opts ...RegisterOption) (ret RegisteredProperty[T], err error) {
	o := loadRegOpts(opts)

	typ := reflect.TypeFor[T]()

	if typ.Implements(protoMessageType) {
		var forDesc T
		desc := any(forDesc).(proto.Message).ProtoReflect().Descriptor()

		ret.registry = r
		ret.namespace = namespace
		reg := registration{
			typ:           typ,
			visibleFields: protoVisibleFieldsOf(desc),
		}
		if typ != structPBType {
			reg.toJSON = protoToJSON(o.protoUseJSONNames)
			reg.fromStruct = protoFromStruct(o.unknownFields)
		}
		err = r.register(o, namespace, reg)
		return
	}

	if typ.Kind() != reflect.Pointer || typ.Elem().Kind() != reflect.Struct {
		err = errors.Reason("properties.Register[%s] used with non-struct-pointer type.", typ).Err()
		return
	}
	if o.protoUseJSONNames {
		err = errors.Reason("properties.Register[%s] - *struct types are incompatible with OptUseJSONNames.", typ).Err()
		return
	}

	ret.registry = r
	ret.namespace = namespace
	err = r.register(o, namespace, registration{
		typ:           typ,
		toJSON:        structToJSON,
		fromStruct:    structFromStruct(o.unknownFields),
		visibleFields: structVisibleFieldsOf(typ),
	})
	return
}

// MustRegister is a slimmed version of Register, to be used at init()-time
// where you statically know that there should never be a registration error.
func MustRegister[T any](r *Registry, namespace string, opts ...RegisterOption) RegisteredProperty[T] {
	ret, err := Register[T](r, namespace, append([]RegisterOption{OptSkipFrames(1)}, opts...)...)
	if err != nil {
		panic(err)
	}
	return ret
}
