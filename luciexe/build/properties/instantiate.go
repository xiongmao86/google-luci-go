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

	"google.golang.org/protobuf/types/known/structpb"

	"go.chromium.org/luci/common/errors"
)

// Instantiate generates a new empty State from this Registry.
//
// This will finalize the registry, preventing any new registrations.
//
// If opts is nil, this uses DefaultInstantiateOptions.
func (r *Registry) Instantiate(opts ...InstantiateOption) (*State, error) {
	o := loadInstOpts(opts)

	r.mu.Lock()
	r.final = true
	r.mu.Unlock()

	s := &State{
		registry:    r,
		outputState: make(map[string]*propertyState, len(r.output)),
		notifyFuncs: o.notifyFuncs,
	}

	for namespace, reg := range r.output {
		ps := &propertyState{
			toJSON: reg.toJSON, // will be nil if typ == structPBType
			// We always initialize the output data.
			data: reflect.New(reg.typ.Elem()).Interface(),
		}
		if reg.typ == structPBType {
			ps.dataIsStructPB = true
			// initialize Fields in the struct so that the output property is
			// immediately usable.
			//
			// As a mild optimization, make sure a top-level Struct has enough space
			// to handle all known outputs.
			targ_length := 0
			if namespace == "" {
				targ_length = len(r.output)
			}
			ps.data.(*structpb.Struct).Fields = make(map[string]*structpb.Value, targ_length)
		}
		s.outputState[namespace] = ps
	}

	return s, s.parseInitialState(o.initialState, o.leftoverFields)
}

func (s *State) parseInitialState(in *structpb.Struct, leftoverFields unknownFieldSetting) error {
	if in == nil {
		return nil
	}

	s.initialData = make(map[string]any, len(s.registry.input))

	myStruct := &structpb.Struct{Fields: make(map[string]*structpb.Value, len(in.Fields))}
	for namespace, v := range in.Fields {
		myStruct.Fields[namespace] = v
	}

	decode := func(reg registration, namespace string, sval *structpb.Struct) error {
		if reg.fromStruct != nil {
			// We need to convert *Struct to the native type, allocate a new native
			// type and then transform *Struct into this.
			s.initialData[namespace] = reflect.New(reg.typ.Elem()).Interface()
			if err := reg.fromStruct(sval, s.initialData[namespace]); err != nil {
				fmtBit := "[%q]"
				name := namespace
				if name == "" {
					fmtBit = "[%s]"
					name = "top-level"
				}
				return errors.Annotate(err, "properties.ParseStruct"+fmtBit, name).Err()
			}
		} else {
			// The native type is *structpb.Struct, so pass it through directly.
			s.initialData[namespace] = sval
		}
		return nil
	}

	var topLevelReg *registration

	for namespace, reg := range s.registry.input {
		// there is an entry for every namespace so that InputValue does not panic
		// errOutputOnly.
		s.initialData[namespace] = nil

		if namespace == "" {
			// we will process the top level property last.
			topLevelReg = &reg
			continue
		}

		// see if this input had any data?
		val, ok := myStruct.Fields[namespace]
		if !ok {
			continue
		}
		// Remove this from myStruct - everything left over will be parsed by the
		// top-level regestered property.
		delete(myStruct.Fields, namespace)

		// In all cases, the target value should be a Struct - get it and then parse
		// it into s.initialData[namespace].
		if sval := val.GetStructValue(); sval != nil {
			if err := decode(reg, namespace, sval); err != nil {
				return err
			}
		} else {
			return errors.Reason(
				"properties.parseInitialState[%q] - input is not Struct (got %T)", namespace, val.GetKind()).Err()
		}
	}

	if leftover := len(myStruct.Fields); leftover > 0 {
		if topLevelReg != nil {
			if err := decode(*topLevelReg, "", myStruct); err != nil {
				return err
			}
		} else if leftoverFields == ignoreUnknownFields {
			// ignore
		} else {
			return errors.Reason(
				"properties.Registry.Instantiate - %d top level properties and no top-level group registered",
				leftover).Err()
		}
	}

	return nil
}
