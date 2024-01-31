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
	"bytes"
	"compress/zlib"
	"encoding/json"
	"fmt"
	"io"
	"io/ioutil"
	"sort"
	"strings"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/datastore"

	apipb "go.chromium.org/luci/swarming/proto/api_v2"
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

// ToJSONProperty serializes a value into a JSON blob property.
//
// Empty maps and lists are stored as nulls.
func ToJSONProperty(val any) (datastore.Property, error) {
	if val == nil {
		return datastore.MkPropertyNI(nil), nil
	}
	blob, err := json.Marshal(val)
	if bytes.Equal(blob, []byte("{}")) || bytes.Equal(blob, []byte("[]")) {
		return datastore.MkPropertyNI(nil), nil
	}
	return datastore.MkPropertyNI(string(blob)), err
}

// FromJSONProperty deserializes a JSON blob property into `val`.
//
// If the property is missing, `val` will be unchanged. Assumes `val` is a list
// or a dict.
//
// Recognizes zlib-compressed properties for compatibility with older entities.
func FromJSONProperty(prop datastore.Property, val any) error {
	propVal, err := prop.Project(datastore.PTBytes)
	if err != nil {
		return err
	}
	blob, _ := propVal.([]byte)
	if len(blob) == 0 {
		return nil
	}

	// This seems to be an uncompressed JSON. Load it as is. Note that zlib
	// compressed data always starts with 0x78 byte (part of the zlib header).
	if blob[0] == '{' || blob[0] == '[' {
		return json.Unmarshal(blob, val)
	}

	// If this doesn't look like JSON, this is likely an older zlib-compressed
	// property. Try to uncompress and load it.
	r, err := zlib.NewReader(bytes.NewBuffer(blob))
	if err != nil {
		return err
	}
	w := bytes.NewBuffer(nil)
	if _, err := io.Copy(w, r); err != nil {
		_ = r.Close()
		return err
	}
	if err := r.Close(); err != nil {
		return err
	}
	return json.Unmarshal(w.Bytes(), val)
}

// LegacyProperty is a placeholder for "recognizing" known legacy properties.
//
// Properties of this type are silently discarded when read (and consequently
// not stored back when written). This is useful for dropping properties that
// were known to exist at some point, but which are no longer used by anything
// at all. If we just ignore them completely, they'll end up in `Extra` maps,
// which we want to avoid (`Extra` is only for truly unexpected properties).
type LegacyProperty struct{}

var _ datastore.PropertyConverter = &LegacyProperty{}

// FromProperty implements datastore.PropertyConverter.
func (*LegacyProperty) FromProperty(p datastore.Property) error {
	return nil
}

// ToProperty implements datastore.PropertyConverter.
func (*LegacyProperty) ToProperty() (datastore.Property, error) {
	return datastore.Property{}, datastore.ErrSkipProperty
}

// SortStringPairs sorts string pairs.
// This was stolen from go.chromium.org/luci/buildbucket/protoutil/tag.go
// and should probably be moved to go.chromium.org/luci/common, but that would
// require a larger refactor, hence the following:
// TODO (crbug.com/1508908): remove this once refactored.
func SortStringPairs(pairs []*apipb.StringPair) {
	sort.Slice(pairs, func(i, j int) bool {
		switch {
		case pairs[i].Key < pairs[j].Key:
			return true
		case pairs[i].Key > pairs[j].Key:
			return false
		default:
			return pairs[i].Value < pairs[j].Value
		}
	})
}

// dimensionsFlatToPb converts a list of k:v pairs into []*apipb.StringListPair.
func dimensionsFlatToPb(flat []string) []*apipb.StringListPair {
	// In the vast majority of cases `flat` is already sorted and we can skip
	// unnecessary maps and resorting. Start with the assumption it is sorted and
	// fallback to a generic implementation if we notice a violation.
	var out []*apipb.StringListPair
	for _, kv := range flat {
		k, v, _ := strings.Cut(kv, ":")
		if len(out) == 0 {
			out = append(out, &apipb.StringListPair{
				Key:   k,
				Value: []string{v},
			})
			continue
		}
		switch prev := out[len(out)-1]; {
		case k == prev.Key:
			switch prevV := prev.Value[len(prev.Value)-1]; {
			case v == prevV:
				// Skip the duplicate.
			case v > prevV:
				prev.Value = append(prev.Value, v)
			default: // v < prevV => the `flat` is not sorted in ascending order
				return dimensionsFlatToPbSlow(flat)
			}
		case k > prev.Key:
			out = append(out, &apipb.StringListPair{
				Key:   k,
				Value: []string{v},
			})
		default: // i.e. k < prev.Key => the `flat` is not sorted in ascending order
			return dimensionsFlatToPbSlow(flat)
		}
	}
	return out
}

// dimensionsFlatToPbSlow is the same as dimensionsFlatToPb, but it doesn't rely
// on `flat` being presorted.
func dimensionsFlatToPbSlow(flat []string) []*apipb.StringListPair {
	sortedCopy := append(make([]string, 0, len(flat)), flat...)
	sort.Strings(sortedCopy)
	return dimensionsFlatToPb(sortedCopy)
}

// MapToStringListPair converts a map[string][]string to []*apipb.StringListPair.
// If keySorting, sorting is applied to the keys.
func MapToStringListPair(p *map[string][]string, keySorting bool) []*apipb.StringListPair {
	if p == nil || len(*p) == 0 {
		return nil
	}
	keys := make([]string, 0, len(*p))
	for k := range *p {
		keys = append(keys, k)
	}
	if keySorting {
		sort.Strings(keys)
	}
	slp := make([]*apipb.StringListPair, len(keys))
	for i, key := range keys {
		slp[i] = &apipb.StringListPair{
			Key:   key,
			Value: (*p)[key],
		}
	}
	return slp
}

// Pack returns a deflate'd buffer of delta encoded varints.
// It implements an integer set compression algorithm based on delta
// encoded varints, which is then deflate'd.
//
// The algorithm is intentionally simple.
//
// This only works with sorted list of integers. The resulting compression level
// can be very high for monotonically increasing sets.
//
// This is ported over from large.py:
// https://source.chromium.org/chromium/_/chromium/infra/luci/luci-py/+/5c9820ff137724e5a4d44164c03ad15df7eb7c03:client/utils/large.py
func Pack(values []int64) ([]byte, error) {
	if len(values) == 0 {
		return []byte{}, nil
	}

	var out bytes.Buffer
	const maxUint = uint64(1 << 63)
	if values[0] < 0 || uint64(values[0]) >= maxUint {
		return nil, fmt.Errorf("Values must be between 0 and 2^63")
	}
	if values[len(values)-1] < 0 || uint64(values[len(values)-1]) >= maxUint {
		return nil, fmt.Errorf("Values must be between 0 and 2^63")
	}

	last := int64(0)
	for _, v := range values {
		if v < last {
			return nil, fmt.Errorf("List must be sorted ascending")
		}
		value := v - last
		last = v

		for value > 127 {
			out.WriteByte(byte((1 << 7) | (value & 0x7F)))
			value >>= 7
		}
		out.WriteByte(byte(value))
	}

	var compressed bytes.Buffer
	w := zlib.NewWriter(&compressed)
	_, err := w.Write(out.Bytes())
	if err != nil {
		return nil, err
	}
	err = w.Close()
	if err != nil {
		return nil, err
	}

	return compressed.Bytes(), nil
}

// Unpack decompresses a deflate'd delta encoded list of varints.
func Unpack(data []byte) ([]int, error) {
	var out []int
	if len(data) == 0 {
		return out, nil
	}

	value := 0
	base := 1
	last := 0

	b := bytes.NewReader(data)
	r, err := zlib.NewReader(b)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	decompressedData, err := ioutil.ReadAll(r)
	if err != nil {
		return nil, err
	}

	for _, d := range decompressedData {
		valByte := int(d)
		value += (valByte & 0x7F) * base
		if valByte&0x80 != 0 {
			base <<= 7
		} else {
			out = append(out, value+last)
			last += value
			value = 0
			base = 1
		}
	}

	return out, nil
}
