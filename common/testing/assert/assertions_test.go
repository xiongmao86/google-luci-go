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

package assert_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/result"
	"go.chromium.org/luci/common/testing/assert/should"
)

// TestAssertSmokeTest checks that our assertion does something reasonable.
func TestAssertSmokeTest(t *testing.T) {
	t.Parallel()

	assert.Assert(t, 1, should.Equal(1))
}

// TestCheckHappyPath tests that a successful check is successful.
func TestCheckHappyPath(t *testing.T) {
	t.Parallel()

	if ok := assert.Check(assert.NoopT{}, 1, should.Equal(1)); !ok {
		t.Error("true should equal itself")
	}
}

// TestCheckSadPath tests that an unsuccessful check is unsuccessful. Note that we need NoopT{} here to
// prevent the real t.Fail from being called.
func TestCheckSadPath(t *testing.T) {
	t.Parallel()

	if ok := assert.Check(assert.NoopT{}, 1, should.Equal(0)); ok {
		t.Error("true should not equal false")
	}
}

// TestAssertions checks that various should comparators return the expected result.
func TestAssertions(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		input   interface{}
		compare result.Comparison[interface{}]
		want    *assert.RecorderT
	}{
		{
			name:    "floating point good",
			input:   float32(100.0),
			compare: should.AlmostEqual[float32](100.0).ToUntyped(),
			want:    &assert.RecorderT{},
		},
		{
			name:    "floating point bad",
			input:   float32(100.0),
			compare: should.AlmostEqual[float32](200.0).ToUntyped(),
			want: &assert.RecorderT{
				Data: []interface{}{"should.AlmostEqual[float32] FAILED",
					"  Because: Actual value was -100.000000 off of target.",
					"  Actual: 100",
					"  Expected: 200 ± 1.1920929e-07",
				},
				FailNowCount: 1,
			},
		},
	}

	for _, tt := range cases {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			got := &assert.RecorderT{}
			assert.Assert(got, tt.input, tt.compare)

			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("unexpected diff (-want +got): %s", diff)
			}
		})
	}
}
