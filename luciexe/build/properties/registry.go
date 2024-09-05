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

// Registry contains a mapping for all known property namespaces.
//
// You can add to this registry with MustRegisterStruct and MustRegisterProto.
type Registry struct {
	mu sync.Mutex

	final bool

	// The key indicates the top-level JSON property.
	//
	// The key "" indicates the codec for the overall message.
	//
	// The value is a function which can construct an empty *struct or
	// proto.Message.
	input  map[string]registration
	output map[string]registration
}

type registrationInfo struct {
	InputLocation string
	InputTypeName string

	OutputLocation string
	OutputTypeName string
}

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
