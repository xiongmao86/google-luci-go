// Copyright 2023 The LUCI Authors.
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

package model

import (
	"encoding/json"
	"fmt"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/datastore"
)

// checkIsHex returns an error if the string doesn't look like a lowercase hex
// string.
func checkIsHex(s string, minLen int) error {
	if len(s) < minLen {
		return errors.New("too small")
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return errors.Reason("bad lowercase hex string %q, wrong char %c", s, c).Err()
		}
	}
	return nil
}

// JSONDictProperty implements datastore.PropertyConverter that can marshal
// a string map with values of type V as an unindexed JSON blob.
type JSONDictProperty[V any] struct {
	// Value is the underlying strongly-typed dict.
	Value map[string]V
}

var _ datastore.PropertyConverter = &JSONDictProperty[int]{}

// ToProperty converts p.Value into a JSON-blob property.
func (p *JSONDictProperty[V]) ToProperty() (datastore.Property, error) {
	blob, err := json.Marshal(&p.Value)
	return datastore.MkPropertyNI(blob), err
}

// FromProperty loads a JSON-blob property into p.Value.
//
// If there's no such property, the Value will be set to `nil`.
func (p *JSONDictProperty[V]) FromProperty(prop datastore.Property) error {
	p.Value = nil
	val, err := prop.Project(datastore.PTBytes)
	if err != nil {
		return err
	}
	if blob, _ := val.([]byte); len(blob) != 0 {
		return json.Unmarshal(blob, &p.Value)
	}
	return nil
}

// JSONDictPropertyFromMap constructs JSONDictProperty given a regular map.
func JSONDictPropertyFromMap[V any](v map[string]V) JSONDictProperty[V] {
	return JSONDictProperty[V]{Value: v}
}

// LegacyNullProperty is a placeholder for "recognizing" legacy properties.
//
// The python side still writes them, but with `null` value. If we just ignore
// them completely from the Go side, they'll end up in `Extra` maps, which we
// want to avoid for known legacy properties.
type LegacyNullProperty struct{}

var _ datastore.PropertyConverter = &LegacyNullProperty{}

// FromProperty implements datastore.PropertyConverter.
func (*LegacyNullProperty) FromProperty(p datastore.Property) error {
	if p.Type() != datastore.PTNull {
		return fmt.Errorf("expecting null, but got %v", p)
	}
	return nil
}

// ToProperty implements datastore.PropertyConverter.
func (*LegacyNullProperty) ToProperty() (datastore.Property, error) {
	return datastore.MkPropertyNI(nil), nil
}
