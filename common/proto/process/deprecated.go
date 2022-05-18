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

package process

import (
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// DeprecatedProcessor will find and produce a Result for every
// deprecated field which is set. Deprecated fields are marked like:
//
//   type name = <tag> [deprecated = true];
type DeprecatedProcessor struct{}

var _ FieldProcessor = DeprecatedProcessor{}

// AppliesTo implements FieldProcessor.
//
// This only applies to set fields indicated as deprecated.
func (DeprecatedProcessor) AppliesTo(field protoreflect.FieldDescriptor) (set, unset bool) {
	if fo := field.Options().(*descriptorpb.FieldOptions); fo != nil {
		return fo.Deprecated != nil && *fo.Deprecated, false
	}
	return
}

// Process implements FieldProcessor.
//
// This will clear (zero) the field in `msg`.
func (DeprecatedProcessor) Process(field protoreflect.FieldDescriptor, msg protoreflect.Message) *Result {
	return &Result{Message: "deprecated"}
}
