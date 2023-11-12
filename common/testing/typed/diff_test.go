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

package typed

import (
	"errors"
	"regexp"
	"testing"
)

// TestDiff tests whether two things are equal or not.
//
// TestDiff is implemented using cmp.Diff and thus the only part of the API
// that's stable is whether the result of cmp.Diff(...) is an empty string or
// not. cmp.Diff will insert random spaces at the ends of lines to make it
// impossible to test against its output. The reason that they do that,
// though, is to give them the freedom to display diffs more informatively in
// the future without breaking people's tests. That seems reasonable to me.
func TestDiff(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		want string
		got  string
		ok   bool
	}{
		{
			name: "empty",
			want: "",
			got:  "",
			ok:   true,
		},
		{
			name: "empty",
			want: "a",
			got:  "",
			ok:   false,
		},
	}

	for _, tt := range cases {
		res := (Diff(tt.got, tt.want) == "")
		switch {
		case res && !tt.ok:
			t.Errorf("case %s unexpectedly true", tt.name)
		case !res && tt.ok:
			t.Errorf("case %s unexpectedly false", tt.name)
		}
	}
}

// TestErrorMatches tests ErrorMatches.
//
// We pay particular attention to edge cases around nil errors and
// patterns that match the empty string.
func TestErrorMatches(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		input   error
		pattern *regexp.Regexp
		ok      bool
	}{
		{
			name:    "empty",
			input:   nil,
			pattern: nil,
			ok:      true,
		},
		{
			name:    "singleton happy path",
			input:   errors.New("a"),
			pattern: regexp.MustCompile("a"),
			ok:      true,
		},
		{
			name:    "singleton is not empty, check error message.",
			input:   errors.New("a"),
			pattern: nil,
			ok:      false,
		},
		{
			name:    "check UUID",
			input:   errors.New("f7545d2c-1573-4f91-ae4f-6967aeb53513"),
			pattern: regexp.MustCompile("1573"),
			ok:      true,
		},
		{
			name:    "singleton matches anything",
			input:   errors.New("a"),
			pattern: regexp.MustCompile(""),
			ok:      true,
		},
		{
			name:    "absence of an error doesn't match nonempty",
			input:   nil,
			pattern: MatchesNonempty(),
			ok:      false,
		},
		{
			name:    "absence of an error does not match anything",
			input:   nil,
			pattern: regexp.MustCompile(""),
			ok:      false,
		},
	}

	for _, tt := range cases {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := ErrorMatches(tt.input, tt.pattern)
			switch {
			case err == nil && !tt.ok:
				t.Error("error is unexpectedly nil")
			case err != nil && tt.ok:
				t.Errorf("unexpected error: %s", err)
			}
		})
	}
}
