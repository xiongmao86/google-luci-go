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

package analysis

import (
	"cloud.google.com/go/bigquery"
	"go.chromium.org/luci/common/errors"
)

type rowLoader struct {
	vals   []bigquery.Value
	schema bigquery.Schema
	err    error
}

func (r *rowLoader) Load(v []bigquery.Value, s bigquery.Schema) error {
	r.vals = v
	r.schema = s
	r.err = nil
	return nil
}

func (r *rowLoader) fieldIndex(fieldName string) (index int, ok bool) {
	for i, field := range r.schema {
		if field.Name == fieldName {
			return i, true
		}
	}
	return -1, false
}

func (r *rowLoader) valueWithType(fieldName string, expectedType bigquery.FieldType, repeated bool) (bigquery.Value, error) {
	i, ok := r.fieldIndex(fieldName)
	if !ok {
		return nil, errors.Reason("field %s is not defined", fieldName).Err()
	}
	fieldType := r.schema[i]
	if fieldType.Type != expectedType {
		return nil, errors.Reason("field %s has type %s, expected type %s", fieldName, fieldType.Type, expectedType).Err()
	}
	if fieldType.Repeated != repeated {
		return nil, errors.Reason("field %s repeated=%v, expected repeated=%v", fieldName, fieldType.Repeated, repeated).Err()
	}
	return r.vals[i], nil
}

func (r *rowLoader) NullString(fieldName string) bigquery.NullString {
	repeated := false
	val, err := r.valueWithType(fieldName, bigquery.StringFieldType, repeated)
	if err != nil {
		r.reportError(err)
		return bigquery.NullString{}
	}
	if val == nil {
		return bigquery.NullString{}
	}
	return bigquery.NullString{Valid: true, StringVal: val.(string)}
}

func (r *rowLoader) String(fieldName string) string {
	val := r.NullString(fieldName)
	if !val.Valid {
		r.reportError(errors.Reason("field %s value is NULL, expected non-null string", fieldName).Err())
		return ""
	}
	return val.String()
}

func (r *rowLoader) NullInt64(fieldName string) bigquery.NullInt64 {
	repeated := false
	val, err := r.valueWithType(fieldName, bigquery.IntegerFieldType, repeated)
	if err != nil {
		r.reportError(err)
		return bigquery.NullInt64{}
	}
	if val == nil {
		return bigquery.NullInt64{}
	}
	return bigquery.NullInt64{Valid: true, Int64: val.(int64)}
}

func (r *rowLoader) Int64(fieldName string) int64 {
	val := r.NullInt64(fieldName)
	if !val.Valid {
		r.reportError(errors.Reason("field %s value is NULL, expected non-null integer", fieldName).Err())
		return -1
	}
	return val.Int64
}

func (r *rowLoader) TopCounts(fieldName string) []TopCount {
	repeated := true
	val, err := r.valueWithType(fieldName, bigquery.RecordFieldType, repeated)
	if err != nil {
		r.reportError(err)
		return nil
	}

	i, _ := r.fieldIndex(fieldName)
	rowSchema := r.schema[i].Schema

	var results []TopCount
	rows := val.([]bigquery.Value)
	for _, row := range rows {
		var nestedLoader rowLoader
		nestedLoader.Load(row.([]bigquery.Value), rowSchema)

		var tc TopCount
		tc.Value = nestedLoader.String("value")
		tc.Count = nestedLoader.Int64("count")
		results = append(results, tc)

		if err := nestedLoader.Error(); err != nil {
			r.reportError(errors.Annotate(err, "field %s", fieldName).Err())
			return nil
		}
	}
	return results
}

func (r *rowLoader) Strings(fieldName string) []string {
	repeated := true
	val, err := r.valueWithType(fieldName, bigquery.StringFieldType, repeated)
	if err != nil {
		r.reportError(err)
		return nil
	}
	rows := val.([]bigquery.Value)
	result := make([]string, 0, len(rows))
	for i, row := range rows {
		if row == nil {
			r.reportError(errors.Annotate(err, "field %s index %v is NULL, expected non-null string", fieldName, i).Err())
			return nil
		}
		result = append(result, row.(string))
	}
	return result
}

func (r *rowLoader) reportError(err error) {
	// Keep the first error that was reported.
	if r.err == nil {
		r.err = err
	}
}

func (r *rowLoader) Error() error {
	return r.err
}
