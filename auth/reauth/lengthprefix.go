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

package reauth

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"reflect"
)

func writeLengthPrefixBytes(w io.Writer, b []byte) error {
	if err := binary.Write(w, binary.BigEndian, uint32(len(b))); err != nil {
		return err
	}

	_, err := w.Write(b)
	return err
}

func readLengthPrefixBytes(r io.Reader) ([]byte, error) {
	var length uint32
	if err := binary.Read(r, binary.BigEndian, &length); err != nil {
		return nil, err
	}

	b := make([]byte, length)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, err
	}

	return b, nil
}

// LengthPrefixMarshal returns length-prefixed conforming to SSH Agent protocol
// (4-byte big endian) length prefix.
func LengthPrefixMarshal(v interface{}) ([]byte, error) {
	val := reflect.ValueOf(v)

	if val.Kind() == reflect.Ptr {
		val = val.Elem()
	}

	// Passthrough byte slices.
	if val.Kind() == reflect.Slice && val.Type().Elem().Kind() == reflect.Uint8 {
		return val.Bytes(), nil
	}

	if val.Kind() != reflect.Struct {
		return nil, fmt.Errorf("Marshal only supports structs, got %s", val.Kind())
	}

	var buf bytes.Buffer

	for i := 0; i < val.NumField(); i++ {
		fieldVal := val.Field(i)
		switch fieldVal.Kind() {
		case reflect.String:
			if err := writeLengthPrefixBytes(&buf, []byte(fieldVal.String())); err != nil {
				return nil, err
			}

		case reflect.Slice:
			// Only byte slice is supported.
			if fieldVal.Type().Elem().Kind() != reflect.Uint8 {
				return nil, fmt.Errorf("Non byte slices aren't supported, got: %v", fieldVal.Type())
			}

			if err := writeLengthPrefixBytes(&buf, fieldVal.Bytes()); err != nil {
				return nil, err
			}

		default:
			return nil, fmt.Errorf("unsupported type: %s", fieldVal.Kind())
		}
	}

	return buf.Bytes(), nil
}

// LengthPrefixUnmarshal decodes length-prefix encoded data into a struct.
// The 'v' argument must be a pointer to a struct.
func LengthPrefixUnmarshal(data []byte, v interface{}) error {
	ptrVal := reflect.ValueOf(v)
	if ptrVal.Kind() != reflect.Ptr {
		return fmt.Errorf("Unmarshal expects a pointer to a struct, got %T", v)
	}
	val := ptrVal.Elem()
	if val.Kind() != reflect.Struct {
		return fmt.Errorf("Unmarshal expects a pointer to a struct, got pointer to %s", val.Kind())
	}

	r := bytes.NewReader(data)
	t := val.Type()

	for i := 0; i < val.NumField(); i++ {
		fieldVal := val.Field(i)
		fieldType := t.Field(i)

		// Skip unexported fields or fields that cannot be set
		if !fieldType.IsExported() || !fieldVal.CanSet() {
			continue
		}

		switch fieldVal.Kind() {
		case reflect.String:
			b, err := readLengthPrefixBytes(r)
			if err != nil {
				return fmt.Errorf("failed to read byte slice length for field %s: %w", fieldType.Name, err)
			}
			fieldVal.SetString(string(b))

		case reflect.Slice:
			if fieldVal.Type().Elem().Kind() != reflect.Uint8 {
				return fmt.Errorf("only byte slices are supported, got: %v", fieldVal.Type())
			}

			b, err := readLengthPrefixBytes(r)
			if err != nil {
				return fmt.Errorf("failed to read byte slice length for field %s: %w", fieldType.Name, err)
			}
			fieldVal.SetBytes(b)

		default:
			return fmt.Errorf("unsupported type for field %s: %s", fieldType.Name, fieldVal.Kind())
		}
	}

	return nil
}
