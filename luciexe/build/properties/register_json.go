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

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
)

func jsonFromStruct(unknownFields unknownFieldSetting, jsonUseNumber bool) func(s *structpb.Struct, target any) error {
	return func(s *structpb.Struct, target any) error {
		jsonBlob, err := protojson.Marshal(s)
		if err != nil {
			return errors.Annotate(err, "jsonFromStruct[%T]", target).Err()
		}
		dec := json.NewDecoder(bytes.NewReader(jsonBlob))
		if jsonUseNumber {
			dec.UseNumber()
		}
		if unknownFields == rejectUnknownFields {
			dec.DisallowUnknownFields()
		}
		return errors.Annotate(dec.Decode(target), "jsonFromStruct[%T]", target).Err()
	}
}

func anyToJSON(source any) []byte {
	buf := &bytes.Buffer{}
	enc := json.NewEncoder(buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(source); err != nil {
		// impossible - we know all the types that `source` could be are json
		// serializable.
		panic(err)
	}
	return buf.Bytes()
}

var jsonToVisibleFields = map[reflect.Type]stringset.Set{}
var jsonToVisibleFieldsMu sync.Mutex

func jsonToVisibleFieldsOf(typ reflect.Type) stringset.Set {
	if typ.Kind() == reflect.Map {
		return nil
	}

	if typ.Kind() != reflect.Pointer {
		panic("impossible")
	}
	el := typ.Elem()
	if el.Kind() != reflect.Struct {
		panic("impossible")
	}

	jsonToVisibleFieldsMu.Lock()
	defer jsonToVisibleFieldsMu.Unlock()

	ret, ok := jsonToVisibleFields[typ]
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

	jsonToVisibleFields[typ] = ret
	return ret
}
