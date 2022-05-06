// Copyright 2022 The LUCI Authors.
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

package descutil

import (
	"fmt"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

type processRequestState struct {
	basePrefix string

	skipOutputOnly   bool
	ignoreRequired   bool
	ignoreDeprecated bool

	cleared    []string
	required   []string
	deprecated []string
}

// ProcessRequestOption is a type definition for the options you can pass to the
// ProcessRequest function.
type ProcessRequestOption func(*processRequestState)

// SkipOutputOnly is a ProcessRequestOption which skips clearing fields
// annotated with OUTPUT_ONLY.
//
// By default ProcessRequest will zero out fields annotated like:
//
//   type field = tag [(google.api.field_behavior) = OUTPUT_ONLY];
func SkipOutputOnly(o *processRequestState) {
	o.skipOutputOnly = true
}

// IgnoreRequired is a ProcessRequestOption which ignores empty fields annotated
// with REQUIRED.
//
// By default ProcessRequest will return an error for empty fields annotated
// like:
//
//   type field = tag [(google.api.field_behavior) = REQUIRED];
func IgnoreRequired(o *processRequestState) {
	o.ignoreRequired = true
}

// IgnoreDeprecated makes ProcessRequest ignore empty fields annotated with
// deprecated.
//
// By default ProcessRequest will return an error for empty fields annotated
// like:
//
//   type field = tag [deprecated = true];
func IgnoreDeprecated(o *processRequestState) {
	o.ignoreDeprecated = true
}

// BasePrefix returns a ProcessRequestOption which allows you to set a custom
// string prefix which will be prepended, verbatim, to all returned field names.
//
// This can be useful if you're calling ProcessRequest on some inner field of
// the request, and want to provide a prefix to contextualize the returned
// field paths.
func BasePrefix(prefix string) ProcessRequestOption {
	return func(o *processRequestState) {
		o.basePrefix = prefix
	}
}

// ProcessRequest iterates over the given msg, and checks/applies various proto
// annotations.
//
// This helps implement runtime solutions for:
//   * https://google.aip.dev/192 - Documentation (deprecated)
//   * https://google.aip.dev/203 - Field behavior documentation (REQUIRED, OUTPUT_ONLY)
//
// By default (if the various Skip* processRequestState
//
// Returns a list of "proto field paths" of:
//   * The `cleared` OUTPUT_ONLY fields which were set in `msg`
//   * The REQUIRED fields which were empty in `msg`
//   * The deprecated fields which were set in `msg`
//
// It is up to the caller how to handle these returned paths (e.g. returning an
// error, logging, filtering them somehow, etc.)
func ProcessRequest(msg proto.Message, opts ...ProcessRequestOption) (cleared, required, deprecated []string) {
	var state processRequestState
	for _, o := range opts {
		o(&state)
	}
	if state.allSkipped() {
		return
	}
	state.process("", msg.ProtoReflect())
	return state.cleared, state.required, state.deprecated
}

func (s *processRequestState) allSkipped() bool {
	return s.ignoreRequired && s.skipOutputOnly && s.ignoreDeprecated
}

func (s *processRequestState) process(ctx string, ref protoreflect.Message) {
	desc := ref.Descriptor()

	fields := desc.Fields()
	for i := 0; i < fields.Len(); i++ {
		field := fields.Get(i)
		fo := field.Options().(*descriptorpb.FieldOptions)
		isSet := ref.Has(field)
		var name string
		getName := func() string {
			if name == "" {
				if ctx == "" {
					name = fmt.Sprintf("%s%s", s.basePrefix, field.Name())
				} else {
					name = fmt.Sprintf("%s.%s", ctx, field.Name())
				}
			}
			return name
		}

		if fo != nil {
			if !s.ignoreDeprecated {
				if dep := fo.Deprecated; dep != nil && *dep && isSet {
					s.deprecated = append(s.deprecated, getName())
				}
			}

			if !s.ignoreRequired || !s.skipOutputOnly {
				fb := proto.GetExtension(fo, annotations.E_FieldBehavior).([]annotations.FieldBehavior)
				for _, behavior := range fb {
					switch behavior {
					case annotations.FieldBehavior_OUTPUT_ONLY:
						if !s.skipOutputOnly && isSet {
							ref.Clear(field)
							isSet = false
							s.cleared = append(s.cleared, getName())
						}

					case annotations.FieldBehavior_REQUIRED:
						if !s.ignoreRequired && !isSet {
							s.required = append(s.required, getName())
						}
					}
				}
			}
		}

		if isSet && field.Kind() == protoreflect.MessageKind {
			name := getName()

			if field.IsList() {
				lst := ref.Get(field).List()
				for v := 0; v < lst.Len(); v++ {
					s.process(fmt.Sprintf("%s[%d]", name, v), lst.Get(v).Message())
				}
			} else if field.IsMap() {
				if field.MapValue().Kind() == protoreflect.MessageKind {
					isString := field.MapKey().Kind() == protoreflect.StringKind

					ref.Get(field).Map().Range(func(key protoreflect.MapKey, val protoreflect.Value) bool {
						var ctx string
						if isString {
							ctx = fmt.Sprintf("%s[%q]", name, key.String())
						} else {
							ctx = fmt.Sprintf("%s[%s]", name, key)
						}
						s.process(ctx, val.Message())
						return true
					})
				}
			} else {
				s.process(name, ref.Get(field).Message())
			}
		}
	}
}
