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

package protowalk

import "google.golang.org/protobuf/reflect/protoreflect"

// FieldProcessor allows processing a set of proto message fields in conjunction
// with the package-level Fields() function.
//
// Typically FieldProcessor implementations will apply to fields with particular
// annotations, but a FieldProcessor can technically react to any field(s) that
// it wants to.
type FieldProcessor interface {
	// Called once per field per message type PER PROCESS and the result is cached by
	// the TYPE NAME of this FieldProcessor (i.e. reflect.TypeOf to observe the
	// package and local type name of the processor) and the full proto message name.
	//
	// Returns an enum of how this processor wants to handle this field.
	//
	// ShouldProcess MUST be a pure function of `field`. Each call to Fields() may
	// have different instances of the FieldProcessor, but the cache for ShouldProcess
	// is global.
	ShouldProcess(field protoreflect.FieldDescriptor) ProcessAttr

	// Process will only be called on fields where ShouldProcess already returned
	// a non-zero ProcessAttr value.
	//
	// Process will never be invoked for a field on an un-set message. That is,
	// technically, someMessage.someField is 'unset', even if someMessage is nil.
	// Even if ShouldProcess returned ProccessUnset, it would still not be called on
	// someField.
	//
	// Should return a non-nil Result if the FieldProcessor actually did
	// something. You do NOT need to set Result.Path; it will be overwritten by
	// the processing function.
	//
	// It is allowed for Process to mutate the value of `field` in `msg`, but
	// mutating other fields is undefined behavior.
	Process(field protoreflect.FieldDescriptor, msg protoreflect.Message) *Result
}
