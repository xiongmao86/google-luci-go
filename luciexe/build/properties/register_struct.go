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
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"sync"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
)

func structFromStruct(unknownFields unknownFieldSetting) func(s *structpb.Struct, target any) error {
	if unknownFields == rejectUnknownFields {
		return func(s *structpb.Struct, target any) error {
			jsonBlob, err := protojson.Marshal(s)
			if err != nil {
				return errors.Annotate(err, "Struct[%T]", target).Err()
			}
			dec := json.NewDecoder(bytes.NewReader(jsonBlob))
			dec.UseNumber()
			dec.DisallowUnknownFields()
			return errors.Annotate(dec.Decode(target), "Struct[%T]", target).Err()
		}
	}

	return func(s *structpb.Struct, target any) error {
		jsonBlob, err := protojson.Marshal(s)
		if err != nil {
			return errors.Annotate(err, "Struct[%T]", target).Err()
		}
		dec := json.NewDecoder(bytes.NewReader(jsonBlob))
		dec.UseNumber()
		if unknownFields == rejectUnknownFields {
			dec.DisallowUnknownFields()
		}
		return errors.Annotate(dec.Decode(target), "Struct[%T]", target).Err()
	}
}

func structToJSON(source any) []byte {
	buf := &bytes.Buffer{}
	enc := json.NewEncoder(buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(source); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

var structToVisibleFields = map[reflect.Type]stringset.Set{}
var structToVisibleFieldsMu sync.Mutex

func structVisibleFieldsOf(typ reflect.Type) stringset.Set {
	if typ.Kind() != reflect.Pointer {
		panic("impossible")
	}
	el := typ.Elem()
	if el.Kind() != reflect.Struct {
		panic("impossible")
	}

	structToVisibleFieldsMu.Lock()
	defer structToVisibleFieldsMu.Unlock()

	ret, ok := structToVisibleFields[typ]
	if ok {
		return ret
	}

	vfields := reflect.VisibleFields(el)
	ret = stringset.New(len(vfields))
	for _, field := range vfields {
		// by default, use the field's name
		name := field.Name
		hasExplicitName := false

		if jtag := field.Tag.Get("json"); jtag != "" {
			if jtag == "-" {
				// user specifically asked to ignore this field
				continue
			}

			jname := strings.Split(jtag, ",")[0]
			if jname != "" {
				name = jname
				hasExplicitName = true
			}
		}
		if !hasExplicitName && field.Anonymous {
			// this field is an anonymous embed without an explicit name - the
			// actual contents will show up elsewhere in vfields.
			continue
		}

		ret.Add(name)
	}

	structToVisibleFields[typ] = ret
	return ret
}
