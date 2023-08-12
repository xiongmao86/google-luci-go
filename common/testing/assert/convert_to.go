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

package assert

import (
	"reflect"

	"go.chromium.org/luci/common/testing/assert/result"
)

// We handle a couple conversion cases.
//
// We only want to perform conversions which are ALWAYS lossless automatically,
// which means:
//   - intX to intY where X <= Y
//   - uintX to uintY where X <= Y
//   - floatX to floatY where X <= Y
//   - complexX to complexY where X <= Y
//   - anything to string, but only if anything is also a string (Convert will
//     allow conversion of numbers and things to string, which is not what we
//     want).
//   - all other default conversions
//
// If you arrive here because Assert(t, something, Comparison[else]) worked in
// a surprising way, you probably need to add more conditions to this function.
//
// Note the "ALWAYS lossless" condition is important - we do not want to allow
// int64(100) -> int8 even though this hasn't lost data. This is because if
// the values in the test change, an assertion which previously was checking
// the value would now fail with a type conversion error. We want this
// conversion to ALWAYS fail with a type conversion error, requiring the test
// author to change the Comparison type or the value type explicitly.
func convertTo[T any](actualAny any) (ret T, rslt *result.Result) {
	// need value of "to" to be assignable
	to := reflect.ValueOf(&ret).Elem()

	if actualAny == nil && to.Kind() == reflect.Interface {
		// just keep to as the default, nil, interface value
		return
	}

	from := reflect.ValueOf(actualAny)
	fromT, toT := from.Type(), to.Type()
	fromK, toK := fromT.Kind(), toT.Kind()
	doConv := func() { to.Set(from.Convert(toT)) }
	errRslt := func() *result.Result {
		return result.New("builtin.LosslessConvertTo", reflect.TypeOf(&ret).Elem()).
			Because("Unable to convert `%T`.", actualAny)
	}

	if to.Kind() == reflect.Interface {
		if fromT.ConvertibleTo(toT) {
			doConv()
		} else {
			rslt = errRslt()
		}
		return
	}

	type op struct {
		lowKind       reflect.Kind
		highKind      reflect.Kind
		losslessCheck func(a, b reflect.Type) bool
	}
	narrowerBits := func(a, b reflect.Type) bool { return a.Bits() <= b.Bits() }
	conversions := []op{
		{reflect.Int, reflect.Int64, narrowerBits},
		{reflect.Uint, reflect.Uint64, narrowerBits},
		{reflect.Float32, reflect.Float64, narrowerBits},
		{reflect.Complex64, reflect.Complex128, narrowerBits},
		{reflect.String, reflect.String, nil},
	}

	for _, o := range conversions {
		if fromK >= o.lowKind && fromK <= o.highKind {
			if toK >= o.lowKind && toK <= o.highKind && (o.losslessCheck == nil || o.losslessCheck(fromT, toT)) {
				doConv()
			} else {
				rslt = errRslt()
			}
			return
		}
	}

	if fromT.ConvertibleTo(toT) {
		doConv()
		return
	}

	rslt = errRslt()
	return
}
