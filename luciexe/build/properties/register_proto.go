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
	"sync"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/structpb"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
)

func protoFromStruct(unknownFields unknownFieldSetting) func(s *structpb.Struct, target any) error {
	if unknownFields == ignoreUnknownFields {
		return func(s *structpb.Struct, target any) error {
			jsonBlob, err := protojson.Marshal(s)
			if err != nil {
				return errors.Annotate(err, "propertyStateStruct.fromStruct").Err()
			}
			opt := protojson.UnmarshalOptions{
				DiscardUnknown: true,
			}
			return errors.Annotate(
				opt.Unmarshal(jsonBlob, target.(proto.Message)), "propertyStateProto.fromStruct").Err()
		}
	}

	return func(s *structpb.Struct, target any) error {
		jsonBlob, err := protojson.Marshal(s)
		if err != nil {
			return errors.Annotate(err, "propertyStateStruct.fromStruct").Err()
		}
		return errors.Annotate(
			protojson.Unmarshal(jsonBlob, target.(proto.Message)), "propertyStateProto.fromStruct").Err()
	}
}

func protoToJSON(useJSONNames bool) func(any) []byte {
	if useJSONNames {
		return func(data any) []byte {
			ret, err := protojson.Marshal(data.(proto.Message))
			if err != nil {
				panic(err)
			}
			return ret
		}
	}

	return func(data any) []byte {
		ret, err := protojson.MarshalOptions{
			UseProtoNames: true,
		}.Marshal(data.(proto.Message))
		if err != nil {
			panic(err)
		}
		return ret
	}
}

var protoToVisibleFields = map[protoreflect.MessageDescriptor]stringset.Set{}
var protoToVisibleFieldsMu sync.Mutex

func protoVisibleFieldsOf(typ protoreflect.MessageDescriptor) stringset.Set {
	protoToVisibleFieldsMu.Lock()
	defer protoToVisibleFieldsMu.Unlock()

	ret, ok := protoToVisibleFields[typ]
	if ok {
		return ret
	}

	fields := typ.Fields()

	ret = stringset.New(fields.Len())
	for i := 0; i < fields.Len(); i++ {
		f := fields.Get(i)
		ret.Add(f.TextName())
		ret.Add(f.JSONName())
	}

	protoToVisibleFields[typ] = ret

	return ret
}
