// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package assertimpl

import (
	"reflect"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// TestRenderValues constructs a value which is a private type in an
// abstraction-breaking way and renders it.
func TestRenderValues(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input *value
		want  []string
	}{
		{
			name:  "nil method receiver",
			input: nil,
			want:  nil,
		},
		{
			name: "basic non-literal",
			input: &value{
				name:  "some-value",
				value: "hi",
			},
			want: []string{
				`  some-value: "hi"`,
			},
		},
		{
			name: "basic literal",
			input: &value{
				name:  "some-value",
				value: verbatimString("hi"),
			},
			want: []string{
				`  some-value: hi`,
			},
		},
	}

	for _, tt := range cases {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tt.want, tt.input.render()); diff != "" {
				t.Errorf("unexpected error: (-want +got): %s", diff)
			}
		})
	}
}

// TestResetName tests that resetting a name changes the correct fields in a struct. It is a very shallow test.
func TestResetName(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		input    *Result
		newName  string
		cmpTypes []reflect.Type
		want     *Result
	}{
		{
			name:     "nil method receiver",
			input:    NewResult("==", reflect.TypeOf(0), reflect.TypeOf(0)),
			newName:  "!=",
			cmpTypes: []reflect.Type{reflect.TypeOf("a"), reflect.TypeOf("a")},
			want:     NewResult("!=", reflect.TypeOf("a"), reflect.TypeOf("a")),
		},
		{
			name:     "simple check",
			input:    NewResult("==", reflect.TypeOf(0), reflect.TypeOf(0)),
			newName:  "!=",
			cmpTypes: []reflect.Type{reflect.TypeOf("a"), reflect.TypeOf("a")},
			want:     NewResult("!=", reflect.TypeOf("a"), reflect.TypeOf("a")),
		},
	}

	for _, tt := range cases {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tt.want, tt.input.ResetName(tt.newName, tt.cmpTypes...), cmp.AllowUnexported(Result{})); diff != "" {
				t.Errorf("unexpected error: (-want +got): %s", diff)
			}
		})
	}
}
