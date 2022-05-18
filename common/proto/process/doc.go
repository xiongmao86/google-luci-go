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

// Package process contains routines for efficiently reacting to field
// annotations on a proto message.
//
// This library defines an interface (FieldProcessor) which you can
// implement to react to any fields you like. This also comes with
// stock implementations for google.api.field_behavior = REQUIRED,
// google.api.field_behavior = OUTPUT_ONLY and deprecated = true
// annotations.
package process

