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

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
)

func (r *Registry) register(o registerOptions, namespace string, topFields stringset.Set, reg registration) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.final {
		return errors.New("Registry is already finalized.")
	}

	_, file, line, ok := runtime.Caller(2 + o.skipFrames)
	if !ok {
		file = "UNKNOWN"
		line = 0
	}
	reg.file, reg.line = file, line

	if r.regs == nil {
		r.regs = make(map[string]registration)
	}

	if cur, ok := r.regs[namespace]; ok {
		return errors.Reason("Registry.register: Namespace %q was already registered at %s:%d",
			namespace, cur.file, cur.line).Err()
	}

	// Check to see if any existing registrations conflict with the new
	// registration.
	if namespace == "" {
		// Registering top-level namespace? Check all other registrations.
		for ns, otherReg := range r.regs {
			if topFields.Has(ns) {
				return errors.Reason(
					"Registry.register: cannot register top-level property namespace - existing entry for %q registered at %s:%d",
					ns, otherReg.file, otherReg.line).Err()
			}
		}
		r.topLevelFields = topFields
	} else {
		// Registering non-top-level? Check to see if there is a top-level namespace,
		// and if so, does it have the namespace we are trying to register.
		if r.topLevelFields != nil {
			if r.topLevelFields.Has(namespace) {
				topLevel := r.regs[""]
				return errors.Reason(
					"Registry.register: cannot register namespace %q - top-level property namespace registered at %s:%d has conflicting field",
					namespace, topLevel.file, topLevel.line).Err()
			}
		}
	}
	r.regs[namespace] = reg

	return nil
}

var (
	protoMessageType = reflect.TypeFor[proto.Message]()
	structPBType     = reflect.TypeFor[*structpb.Struct]()
	textUnmarshalTyp = reflect.TypeFor[encoding.TextUnmarshaler]()
)

// RegisterIn registers an input-only property.
func RegisterIn[InT any](r *Registry, namespace string, opts ...RegisterOption) (ret RegisteredPropertyIn[InT], err error) {
	o := loadRegOpts(opts)

	typIn := reflect.TypeFor[InT]()
	if err = checkTypOk(typIn); err != nil {
		err = errors.Annotate(err, "RegisterIn[%T]", *new(InT)).Err()
		return
	}

	var topFields stringset.Set
	if namespace == "" {
		topFields = getVisibleFields(typIn)
	}

	err = r.register(o, namespace, topFields, registration{
		typIn:      typIn,
		parseInput: mkInputParser(o, typIn),
	})
	if err == nil {
		ret.registry = r
		ret.namespace = namespace
		ret.inTIsMap = typIn.Kind() == reflect.Map
	}
	return
}

// RegisterOut registers an output-only property.
func RegisterOut[OutT any](r *Registry, namespace string, opts ...RegisterOption) (ret RegisteredPropertyOut[OutT], err error) {
	o := loadRegOpts(opts)

	typOut := reflect.TypeFor[OutT]()
	if err = checkTypOk(typOut); err != nil {
		err = errors.Annotate(err, "RegisterOut[%T]", *new(OutT)).Err()
		return
	}

	var topFields stringset.Set
	if namespace == "" {
		topFields = getVisibleFields(typOut)
	}

	err = r.register(o, namespace, topFields, registration{
		typOut:          typOut,
		serializeOutput: mkOutputSerializer(o, typOut),
	})
	if err == nil {
		ret.registry = r
		ret.namespace = namespace
	}
	return
}

func mkInputParser(o registerOptions, typ reflect.Type) inputParser {
	if typ.Implements(protoMessageType) {
		if typ == structPBType {
			return nil
		}
		return protoFromStruct(o.unknownFields)
	}

	return jsonFromStruct(o.unknownFields, o.jsonUseNumber)
}

func mkOutputSerializer(o registerOptions, typ reflect.Type) outputSerializer {
	if typ.Implements(protoMessageType) {
		if typ == structPBType {
			return nil
		}
		return protoToJSON(o.protoUseJSONNames)
	}

	return anyToJSON
}

func getVisibleFields(typs ...reflect.Type) stringset.Set {
	var ret stringset.Set
	for _, typ := range typs {
		var set stringset.Set
		if typ == protoMessageType {
			set = protoVisibleFieldsOf(typ)
		}
		set = jsonToVisibleFieldsOf(typ)
		if ret == nil {
			ret = set
		} else {
			ret = ret.Union(set)
		}
	}
	return ret
}

func checkTypOk(typ reflect.Type) error {
	// proto message first
	if typ.Implements(protoMessageType) {
		return nil
	}

	if typ.Kind() == reflect.Map {
		// map[string]* types
		ktyp := typ.Key()
		kknd := ktyp.Kind()
		if !(kknd == reflect.String || kknd == reflect.Int || ktyp.Implements(textUnmarshalTyp)) {
			return errors.Reason("properties.Register[%s] used with map with non-string, non-int keys.", typ).Err()
		}
	} else {
		// struct pointer types
		if typ.Kind() != reflect.Pointer || typ.Elem().Kind() != reflect.Struct {
			return errors.Reason("properties.Register[%s] used with non-struct-pointer type.", typ).Err()
		}
	}

	return nil
}

// RegisterInOut registers property which can be used for input or output, where
// the input and output types are different. See `Register` if input and output
// types match.
func RegisterInOut[InT, OutT any](r *Registry, namespace string, opts ...RegisterOption) (ret RegisteredProperty[InT, OutT], err error) {
	o := loadRegOpts(opts)

	typIn := reflect.TypeFor[InT]()
	if err = checkTypOk(typIn); err != nil {
		err = errors.Annotate(err, "RegisterIn[%T]", *new(InT)).Err()
		return
	}

	typOut := reflect.TypeFor[OutT]()
	if err = checkTypOk(typOut); err != nil {
		err = errors.Annotate(err, "RegisterOut[%T]", *new(OutT)).Err()
		return
	}

	var topFields stringset.Set
	if namespace == "" {
		topFields = getVisibleFields(typIn, typOut)
	}

	err = r.register(o, namespace, topFields, registration{
		typIn:      typIn,
		parseInput: mkInputParser(o, typIn),

		typOut:          typOut,
		serializeOutput: mkOutputSerializer(o, typOut),
	})
	if err == nil {
		ret.RegisteredPropertyIn.registry = r
		ret.RegisteredPropertyIn.namespace = namespace
		ret.RegisteredPropertyIn.inTIsMap = typIn.Kind() == reflect.Map
		ret.RegisteredPropertyOut.registry = r
		ret.RegisteredPropertyOut.namespace = namespace
	}
	return
}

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
func Register[T any](r *Registry, namespace string, opts ...RegisterOption) (ret RegisteredProperty[T, T], err error) {
	return RegisterInOut[T, T](r, namespace, append([]RegisterOption{OptSkipFrames(1)}, opts...)...)
}

// MustRegister is a slimmed version of Register, to be used at init()-time
// where you statically know that there should never be a registration error.
func MustRegister[T any](r *Registry, namespace string, opts ...RegisterOption) RegisteredProperty[T, T] {
	ret, err := Register[T](r, namespace, append([]RegisterOption{OptSkipFrames(1)}, opts...)...)
	if err != nil {
		panic(err)
	}
	return ret
}

// MustRegisterIn is a slimmed version of RegisterIn, to be used at init()-time
// where you statically know that there should never be a registration error.
func MustRegisterIn[InT any](r *Registry, namespace string, opts ...RegisterOption) RegisteredPropertyIn[InT] {
	ret, err := RegisterIn[InT](r, namespace, append([]RegisterOption{OptSkipFrames(1)}, opts...)...)
	if err != nil {
		panic(err)
	}
	return ret
}

// MustRegisterOut is a slimmed version of RegisterOut, to be used at init()-time
// where you statically know that there should never be a registration error.
func MustRegisterOut[OutT any](r *Registry, namespace string, opts ...RegisterOption) RegisteredPropertyOut[OutT] {
	ret, err := RegisterOut[OutT](r, namespace, append([]RegisterOption{OptSkipFrames(1)}, opts...)...)
	if err != nil {
		panic(err)
	}
	return ret
}

// MustRegisterInOut is a slimmed version of RegisterInOut, to be used at init()-time
// where you statically know that there should never be a registration error.
func MustRegisterInOut[InT, OutT any](r *Registry, namespace string, opts ...RegisterOption) RegisteredProperty[InT, OutT] {
	ret, err := RegisterInOut[InT, OutT](r, namespace, append([]RegisterOption{OptSkipFrames(1)}, opts...)...)
	if err != nil {
		panic(err)
	}
	return ret
}
