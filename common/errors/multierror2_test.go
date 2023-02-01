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

package errors

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// TestSequenceBuilder tests the sequence builder fluent interface with a few error messages.
//
// The error message emitted by the sequence builder distinguishes nested and non-nested error sequences
// and counts the number of non-nil errors contained therein.
func TestSequenceBuilder(t *testing.T) {
	t.Parallel()

	const noError = "fcf4e9d9-7082-4561-afaf-b55583edfc0f"

	cases := []struct {
		err      error
		expected string
	}{
		{
			err:      NewSequenceBuilder().MakeError(),
			expected: noError,
		},
		{
			err:      NewSequenceBuilder().Extend(nil).MakeError(),
			expected: noError,
		},
		{
			err:      NewSequenceBuilder().Extend(errors.New("甲")).MakeError(),
			expected: "甲",
		},
		{
			err:      NewSequenceBuilder().Extend(errors.New("甲"), errors.New("乙")).MakeError(),
			expected: "甲 (and 1 other error)",
		},
		{
			err:      NewSequenceBuilder().Extend(errors.New("甲"), errors.New("乙"), errors.New("丙")).MakeError(),
			expected: "甲 (and 2 other errors)",
		},
		{
			err:      NewSequenceBuilder().Extend(NewSequenceBuilder().Extend(errors.New("甲")).MakeError()).MakeError(),
			expected: `nested error containing "甲"`,
		},
		{
			err:      NewSequenceBuilder().Extend(NewSequenceBuilder().Extend(errors.New("甲")).MakeError(), errors.New("乙"), errors.New("丙")).MakeError(),
			expected: `nested error containing "甲" (and 2 other errors)`,
		},
	}

	for _, tt := range cases {
		tt := tt
		actual := noError
		if tt.err != nil {
			actual = tt.err.Error()
		}
		if diff := cmp.Diff(tt.expected, actual); diff != "" {
			t.Errorf("unexpected diff (-want +got): %s", diff)
		}
	}
}
