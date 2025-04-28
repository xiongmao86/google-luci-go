// Copyright 2025 The LUCI Authors.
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

// Package yaml is an implementation of the API of the deprecated
// https://github.com/go-yaml/yaml (v2 API) using the non-deprecated
// https://github.com/goccy/go-yaml.
package yaml

import (
	goyaml "github.com/goccy/go-yaml"
)

// LegacyMarshaler supports marshaling yaml
type LegacyMarshaler interface {
	MarshalYAML() (interface{}, error)
}

// Marshal is a deprecated method that calls MarshalYAML instead of structurally
// marshalling the thing.
func Marshal(item LegacyMarshaler) (interface{}, error) {
	return item.MarshalYAML()
}

// MarshalStructural is the new Marshal, use it whenever possible.
var MarshalStructural = goyaml.Marshal

// Unmarshal unmarshals stuff.
var Unmarshal = goyaml.Unmarshal
