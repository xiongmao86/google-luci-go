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

	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
)

func (r *Registry) register(o registerOptions, typ reflect.Type, namespace string, cb func() codec, hasField func(string) bool) error {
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
				if hasField(ns) {
					return errors.Reason(
						"Registry.register: cannot register top-level property namespace - existing entry for %q registered at %s:%d",
						ns, reg.file, reg.line).Err()
				}
			}
		} else {
			// Registering non-top-level? Check to see if there is a top-level namespace,
			// and if so, does it have the namespace we are trying to register.
			if topLevel, hasTopLevel := (*m)[""]; hasTopLevel {
				if topLevel.hasField(namespace) {
					return errors.Reason(
						"Registry.register: cannot register namespace %q - top-level property namespace registered at %s:%d has conflicting field",
						namespace, topLevel.file, topLevel.line).Err()
				}
			}
		}

		(*m)[namespace] = registration{cb, hasField, typ, file, line}
	}

	return nil
}

// RegisterProto adds a proto message as the type for the given namespace.
//
// S must be a pointer to a struct type, e.g. `RegisterProto[*MyMessage]`
// and will be encoded/decoded with "protojson".
//
// If namespace is "", this will be the property namespace for the 'top level'
// property message.
//
// When parsing input properties, unknown fields will be handled according to
// `unknownFields`.
//
// Returns a RegisteredProto which can be used to access this namespace in
// a State generated from this Registry (and ONLY from this Registry).
func RegisterProto[M proto.Message](r *Registry, namespace string, opts ...RegisterOption) (*RegisteredProto[M], error) {
	o := loadRegOpts(opts)

	typ := reflect.TypeFor[M]()
	el := typ.Elem()

	var forDesc M
	fields := forDesc.ProtoReflect().Descriptor().Fields()

	var fieldNameCache stringset.Set

	err := r.register(o, typ, namespace, func() codec {
		return &propertyStateProto{
			data:          reflect.New(el).Interface().(proto.Message),
			unknownFields: o.unknownFields,
			useJSONNames:  o.protoUseJSONNames,
		}
	}, func(fieldName string) bool {
		if fieldNameCache == nil {
			fieldNameCache = stringset.New(fields.Len())
			for i := 0; i < fields.Len(); i++ {
				f := fields.Get(i)
				if o.protoUseJSONNames {
					fieldNameCache.Add(f.TextName())
				} else {
					fieldNameCache.Add(f.JSONName())
				}
			}
		}

		return fieldNameCache.Has(fieldName)
	})
	if err != nil {
		return nil, err
	}
	return &RegisteredProto[M]{r, namespace}, nil
}

// MustRegisterProto is a slimmed version of RegisteredProtoOpts, to be used at
// init()-time where you statically know that there should never be
// a registration error.
func MustRegisterProto[M proto.Message](r *Registry, namespace string, opts ...RegisterOption) *RegisteredProto[M] {
	ret, err := RegisterProto[M](r, namespace, append([]RegisterOption{OptSkipFrames(1)}, opts...)...)
	if err != nil {
		panic(err)
	}
	return ret
}

// RegisterStruct adds a Go struct as the type for the given namespace.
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
// Returns a RegisteredStruct which can be used to access this namespace in
// a State generated from this Registry (and ONLY from this Registry).
func RegisterStruct[S any](r *Registry, namespace string, opts ...RegisterOption) (*RegisteredStruct[S], error) {
	o := loadRegOpts(opts)

	typ := reflect.TypeFor[S]()
	if typ.Kind() != reflect.Pointer || typ.Elem().Kind() != reflect.Struct {
		panic(fmt.Sprintf("properties.MustRegisterStruct[%s] used with non-struct-pointer type.", typ))
	}
	if typ.Implements(reflect.TypeFor[proto.Message]()) {
		panic(fmt.Sprintf("properties.MustRegisterStruct[%s] used with proto.Message type (use MustRegisterProto).", typ))
	}
	el := typ.Elem()

	var fieldNameCache stringset.Set

	err := r.register(o, typ, namespace, func() codec {
		return &propertyStateStruct{
			data:          reflect.New(el).Interface(),
			unknownFields: o.unknownFields,
		}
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
	if err != nil {
		return nil, err
	}
	return &RegisteredStruct[S]{r, namespace}, nil
}

// MustRegisterStruct is a slimmed version of RegisterStruct, to be used at
// init()-time where you statically know that there should never be
// a registration error.
func MustRegisterStruct[S any](r *Registry, namespace string, opts ...RegisterOption) *RegisteredStruct[S] {
	ret, err := RegisterStruct[S](r, namespace, append([]RegisterOption{OptSkipFrames(1)}, opts...)...)
	if err != nil {
		panic(err)
	}
	return ret
}
