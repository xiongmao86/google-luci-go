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
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// ProtoPathItem is a single step in a ProtoPath.
type ProtoPathItem interface {
	fmt.Stringer

	// Retrieve applies this ProtoPathItem to the given Value.
	//
	// If it fails, returns a Value where v.IsValid() == false.
	Retrieve(protoreflect.Value) protoreflect.Value
}

// ProtoPathField is a ProtoPathItem which indicates field access in a Message.
type ProtoPathField struct{ protoreflect.FieldDescriptor }

var _ ProtoPathItem = ProtoPathField{}

// Retrieve implements ProtoPathItem
func (f ProtoPathField) Retrieve(v protoreflect.Value) (ret protoreflect.Value) {
	if msg, ok := v.Interface().(protoreflect.Message); ok {
		ret = msg.Get(f.FieldDescriptor)
	}
	return
}

func (f ProtoPathField) String() string {
	return fmt.Sprintf(".%s", f.FieldDescriptor.Name())
}

// ProtoPathListIdx is a ProtoPathItem which indicates the indexing of
// a repeated field.
type ProtoPathListIdx int

var _ ProtoPathItem = ProtoPathListIdx(0)

// Retrieve implements ProtoPathItem
func (i ProtoPathListIdx) Retrieve(v protoreflect.Value) (ret protoreflect.Value) {
	if lst, ok := v.Interface().(protoreflect.List); ok {
		ret = lst.Get(int(i))
	}
	return
}

func (i ProtoPathListIdx) String() string {
	return fmt.Sprintf("[%d]", i)
}

// ProtoPathMapKey is a ProtoPathItem which indicates the indexing of
// a map field.
type ProtoPathMapKey protoreflect.MapKey

var _ ProtoPathItem = ProtoPathMapKey{}

// Retrieve implements ProtoPathItem
func (k ProtoPathMapKey) Retrieve(v protoreflect.Value) (ret protoreflect.Value) {
	if m, ok := v.Interface().(protoreflect.Map); ok {
		ret = m.Get(protoreflect.MapKey(k))
	}
	return
}

func (k ProtoPathMapKey) String() string {
	mk := protoreflect.MapKey(k)
	if strk, ok := mk.Interface().(string); ok {
		return fmt.Sprintf("[%q]", strk)
	}
	return fmt.Sprintf("[%s]", mk.String())
}

// ProtoPath is a series of tokens to indicate some (possibly nested) field
// within a Message.
type ProtoPath []ProtoPathItem

// String implements fmt.Stringer.
//
// Formats the ProtoPath in a way that makes sense to humans.
func (p ProtoPath) String() string {
	bld := strings.Builder{}
	for _, itm := range p {
		bld.WriteString(itm.String())
	}
	return bld.String()
}

// Retrieve applies this ProtoPath to a proto.Message, returning the Value
// indicated.
//
// If the ProtoPath doesn't match a path in `msg` (i.e. the ProtoPath came from
// a different type of Message), returns an invalid Value.
func (p ProtoPath) Retrieve(msg proto.Message) protoreflect.Value {
	v := protoreflect.ValueOf(msg.ProtoReflect())

	for _, itm := range p {
		v = itm.Retrieve(v)
	}

	return v
}
