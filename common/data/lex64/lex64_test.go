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

package lex64

import (
	"encoding/hex"
	"sort"
	"strings"
	"testing"
	"testing/quick"

	"github.com/google/go-cmp/cmp"
)

// TestAlphabet checks that the alphabet is in lexicographic order.
func TestAlphabet(t *testing.T) {
	t.Parallel()

	as := []string{}
	for _, alphabet := range []string{alphabetV1, alphabetV2} {
		as = append(as, alphabet)
		as = append(as, "-"+alphabet)
	}

	for _, alphabet := range as {
		chars := strings.Split(alphabet, "")
		sort.Strings(chars)
		sortedAlphabet := strings.Join(chars, "")

		if diff := cmp.Diff(sortedAlphabet, alphabet); diff != "" {
			t.Errorf("unexpected diff (-want +got): %s", diff)
		}
	}
}

// TestEncodeAndDecode tests that encoding and decoding work and roundtrip as
// expected.
func TestEncodeAndDecode(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		in    string
		outV1 string
		outV2 string
	}{
		{
			name:  "F1F2F3",
			in:    "\xF1\xF2\xF3",
			outV1: "wUAn",
			outV2: "wUAn",
		},
		{
			name:  "empty string",
			in:    "",
			outV1: "",
			outV2: "",
		},
		{
			name:  "single char",
			in:    "\x00",
			outV1: "00",
			outV2: "..",
		},
		{
			name:  "random string",
			in:    "\x67\x9a\x5c\x48\xbe\x97\x27\x75\xdf\x6a",
			outV1: "OtdRHAuM9rMUPV",
			outV2: "OtdRHAuM8rMUPV",
		},
	}

	for _, tt := range cases {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			for _, a := range []struct {
				out  string
				opts []encodingOption
			}{
				{
					tt.outV1,
					[]encodingOption{WithScheme(V1)},
				},
				{
					tt.outV2,
					[]encodingOption{WithScheme(V2)},
				},
			} {
				in := []byte(tt.in)
				actual, err := Encode(in, a.opts...)
				if err != nil {
					t.Errorf("unexpected error for subtest %q: %s", tt.name, err)
				}
				expected := a.out

				if diff := cmp.Diff(expected, actual); diff != "" {
					t.Errorf("unexpected diff during encoding for subtest %q (-want +got): %s", tt.name, diff)
				}

				roundTrip, err := Decode(actual, a.opts...)
				if err != nil {
					t.Errorf("unexpected error for subtest %q: %s", tt.name, err)
				}
				if diff := cmp.Diff(
					hex.EncodeToString(in),
					hex.EncodeToString(roundTrip),
				); diff != "" {
					t.Errorf("unexpected diff during decoding for subtest %q (-want +got): %s", tt.name, diff)
				}
			}
		})
	}
}

// TestRoundTripEquality tests that encoding and decoding with padding
// round-trips.
func TestRoundTripEquality(t *testing.T) {
	t.Parallel()

	for _, v := range []struct {
		opts []encodingOption
	}{
		{
			opts: []encodingOption{WithScheme(V1)},
		},
		{
			opts: []encodingOption{WithScheme(V1Padding)},
		},
		{
			opts: []encodingOption{WithScheme(V2)},
		},
		{
			opts: []encodingOption{WithScheme(V2Padding)},
		},
	} {
		roundTrip := func(a []byte) bool {
			encoded, err := Encode(a, v.opts...)
			if err != nil {
				panic(err.Error())
			}
			decoded, err := Decode(encoded, v.opts...)
			if err != nil {
				panic(err.Error())
			}
			return cmpBytes(a, decoded) == 0
		}

		if err := quick.Check(roundTrip, nil); err != nil {
			t.Errorf("unexpected error: %s", err)
		}
	}
}

// TestPreservationOfComparisonOrder tests that encoding with padding preserves
// comparison order.
func TestPreservationOfComparisonOrder(t *testing.T) {
	t.Parallel()

	for _, v := range []struct {
		name string
		opts []encodingOption
	}{
		{
			name: "current",
			opts: nil,
		},
		{
			name: "current with padding",
			opts: []encodingOption{WithScheme(V2Padding)},
		},
		{
			name: "legacy",
			opts: []encodingOption{WithScheme(V1)},
		},
		{
			name: "legacy with padding",
			opts: []encodingOption{WithScheme(V1Padding)},
		},
	} {
		t.Run(v.name, func(t *testing.T) {
			t.Parallel()
			expected := func(a []byte, b []byte) int {
				return cmpBytes(a, b)
			}

			actual := func(a []byte, b []byte) int {
				a1, err := Encode(a, v.opts...)
				if err != nil {
					panic(err.Error())
				}
				b1, err := Encode(b, v.opts...)
				if err != nil {
					panic(err.Error())
				}
				return strings.Compare(a1, b1)
			}
			if err := quick.CheckEqual(expected, actual, &quick.Config{
				MaxCount: 10000,
			}); err != nil {
				t.Errorf("unexpected error: %s", err)
			}
		})
	}
}

// TestInputTruncation tests that using the padding-less encoder is equivalent
// to using padding and then removing the padding chars.
func TestInputTruncation(t *testing.T) {
	t.Parallel()

	for _, v := range []struct {
		opts  []encodingOption
		opts2 []encodingOption
	}{
		{
			opts:  []encodingOption{WithScheme(V2Padding)},
			opts2: []encodingOption{WithScheme(V2)},
		},
		{
			opts:  []encodingOption{WithScheme(V1Padding)},
			opts2: []encodingOption{WithScheme(V1)},
		},
	} {
		expected := func(b []byte) string {
			out, err := Encode(b, v.opts...)
			if err != nil {
				panic(err.Error())
			}
			return strings.Trim(out, "-")
		}
		actual := func(b []byte) string {
			out, err := Encode(b, v.opts2...)
			if err != nil {
				panic(err.Error())
			}
			return out
		}
		if err := quick.CheckEqual(expected, actual, nil); err != nil {
			t.Errorf("unexpected error: %s", err)
		}
	}
}

// TestConcatenation tests that encoding and decoding with padding respects concatenation.
func TestConcatenation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input [][]byte
	}{
		{
			name:  "empty",
			input: [][]byte{[]byte("a"), []byte("b")},
		},
	}

	for _, v := range []struct {
		opts []encodingOption
	}{
		{
			opts: []encodingOption{WithScheme(V1)},
		},
		{
			opts: []encodingOption{WithScheme(V2)},
		},
	} {
		for _, tt := range cases {
			var out []string
			for _, b := range tt.input {
				b2, err := Encode(b, v.opts...)
				if err != nil {
					panic(err.Error())
				}
				out = append(out, b2)
			}

			roundTripped, err := Decode(strings.Join(out, ""), v.opts...)
			if err != nil {
				t.Errorf("failure on %q: %s", prettyPrintBytes(tt.input), err)
			}
			var joinedInput []byte
			for _, segment := range tt.input {
				joinedInput = append(joinedInput, segment...)
			}

			expected := (joinedInput)
			actual := (roundTripped)

			if diff := cmp.Diff(expected, actual); diff != "" {
				t.Errorf("(-want +got): %s", diff)
			}
		}
	}
}

// prettyPrint pretty prints some bytes. It is lossy. That is okay.
func prettyPrintBytes(msg [][]byte) string {
	var out []string
	for _, item := range msg {
		out = append(out, string(item))
	}
	return strings.Join(out, ",")
}

// cmpString compares two sequences of bytes and returns +1, 0, or -1.
func cmpBytes(a []byte, b []byte) int {
	return strings.Compare(string(a), string(b))
}
