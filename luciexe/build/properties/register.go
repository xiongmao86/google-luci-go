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
	"encoding"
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
			for ns, otherReg := range *m {
				if otherReg.visibleFields.Has(ns) {
					return errors.Reason(
						"Registry.register: cannot register top-level property namespace - existing entry for %q registered at %s:%d",
						ns, otherReg.file, otherReg.line).Err()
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
	textUnmarshalTyp = reflect.TypeFor[encoding.TextUnmarshaler]()
)

// Register adds a proto message, struct or map as the type for the given
// namespace.
//
// T must be one of the following (in order of preference):
//   - A proto.Message (e.g. `Register[*MyProtoMessage]`) - this will be
//     encoded with "google.golang.org/protobuf/encoding/protojson".
//   - A pointer to a struct type (e.g. `Register[*MyStruct]`) - this will be
//     encoded with "encoding/json".
//   - A map with a string-like, int-like, or encoding.TextUnmarshaler key to
//     any type that encoding/json can decode into.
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
// When parsing input properties, unknown fields can be ignored with
// OptIgnoreUnknownFields().
//
// If the top level type is a *structpb.Struct or a map type, it will simply
// collect all otherwise-unaccounted-for top-level keys. In this case, if
// state.Serialize() would case a top-level property to be overwritten by
// a namespace, it will return an error.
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

	// proto message first
	if typ.Implements(protoMessageType) {
		var forDesc T
		desc := any(forDesc).(proto.Message).ProtoReflect().Descriptor()

		ret.registry = r
		ret.namespace = namespace
		reg := registration{
			typ: typ,
		}
		if typ != structPBType {
			// *Struct effectively has no visible fields - it is an empty canvas :)
			reg.visibleFields = protoVisibleFieldsOf(desc)
			reg.toJSON = protoToJSON(o.protoUseJSONNames)
			reg.fromStruct = protoFromStruct(o.unknownFields)
		}
		err = r.register(o, namespace, reg)
		return
	}

	if o.protoUseJSONNames {
		err = errors.Reason("properties.Register[%s] - *struct types are incompatible with OptUseJSONNames.", typ).Err()
		return
	}

	if typ.Kind() == reflect.Map {
		// map[string]* types
		ktyp := typ.Key()
		kknd := ktyp.Kind()
		if !(kknd == reflect.String || kknd == reflect.Int || ktyp.Implements(textUnmarshalTyp)) {
			err = errors.Reason("properties.Register[%s] used with map with non-string, non-int keys.", typ).Err()
			return
		}
		ret.isMap = true
	} else {
		// struct pointer types
		if typ.Kind() != reflect.Pointer || typ.Elem().Kind() != reflect.Struct {
			err = errors.Reason("properties.Register[%s] used with non-struct-pointer type.", typ).Err()
			return
		}
	}

	ret.registry = r
	ret.namespace = namespace
	err = r.register(o, namespace, registration{
		typ:           typ,
		toJSON:        anyToJSON,
		fromStruct:    jsonFromStruct(o.unknownFields, o.jsonUseNumber),
		visibleFields: jsonToVisibleFieldsOf(typ),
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
