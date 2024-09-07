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
	"sync"

	structpb "github.com/golang/protobuf/ptypes/struct"

	"go.chromium.org/luci/common/data/stringset"
)

type registration struct {
	typ           reflect.Type
	toJSON        func(source any) []byte
	fromStruct    func(s *structpb.Struct, target any) error
	visibleFields stringset.Set

	file string
	line int
}

func (r registration) makeData() any {
	if r.typ.Kind() == reflect.Map {
		mapPtr := reflect.New(r.typ)
		mapPtr.Elem().Set(reflect.MakeMap(r.typ))
		return mapPtr.Interface()
	}
	return reflect.New(r.typ.Elem()).Interface()
}

// Registry contains a mapping for all known property namespaces.
//
// You can add to this registry with Register.
type Registry struct {
	mu sync.Mutex

	final bool

	// These are the separate registration tracks for input and output properties
	// keyed on namespace. The key "" indicates the top-level property.
	//
	// Note that by default, Register will put a registration into both of these
	// maps, but this behavior can be modified if the user supplies OptInputOnly
	// or OptOutputOnly.
	input  map[string]registration
	output map[string]registration
}

// registrationInfo is currently just for testing, but this will be expanded
// later to allow a Registry to print out all registered namespaces and details
// about the registration types.
//
// This information will eventually be used to populate a `-help` page for
// luciexe's using the go.chromium.org/luci/luciexe/build library.
type registrationInfo struct {
	InputLocation string
	InputTypeName string

	OutputLocation string
	OutputTypeName string
}

// see comment on registrationInfo
func (r *Registry) listRegistrations() map[string]*registrationInfo {
	r.mu.Lock()
	defer r.mu.Unlock()

	ret := make(map[string]*registrationInfo, len(r.input)+len(r.output))
	for ns, reg := range r.input {
		itm, ok := ret[ns]
		if !ok {
			itm = &registrationInfo{}
			ret[ns] = itm
		}
		itm.InputLocation = fmt.Sprintf("%s:%d", reg.file, reg.line)
		itm.InputTypeName = reg.typ.String()
	}
	for ns, reg := range r.output {
		itm, ok := ret[ns]
		if !ok {
			itm = &registrationInfo{}
			ret[ns] = itm
		}
		itm.OutputLocation = fmt.Sprintf("%s:%d", reg.file, reg.line)
		itm.OutputTypeName = reg.typ.String()
	}

	return ret
}
