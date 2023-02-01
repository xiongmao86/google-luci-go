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
			err:      NewSequenceBuilder().Extend(errors.New("86a280b8-56bd-4750-beb7-f0554334bfc0")).MakeError(),
			expected: "86a280b8-56bd-4750-beb7-f0554334bfc0",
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
