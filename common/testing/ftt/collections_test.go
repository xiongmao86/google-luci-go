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

package ftt

import (
	"testing"

	"go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/should"
)

func TestTopLevelTableImplicit(t *testing.T) {
	t.Parallel()
	// implicit names
	tt := []string{"a", "b", "c"}
	idx := 0

	RunEach(t, tt, func(t *Test, input string) {
		assert.Assert(t, input, should.Resemble(tt[idx]))
		idx++
	})
}

func TestTopLevelTableMember(t *testing.T) {
	t.Parallel()
	// implicit names
	type testCase struct {
		Name string

		Value int64
	}
	tt := []*testCase{
		{"one", 1},
		{"two", 2},
		{"three", 3},
	}
	idx := 0

	RunEach(t, tt, func(t *Test, input *testCase) {
		assert.Assert(t, input, should.Resemble(tt[idx]))
		idx++
	})
}

func TestTopLevelTableNumeric(t *testing.T) {
	t.Parallel()
	// implicit names
	type testCase struct {
		Value int64
	}
	tt := []*testCase{
		{1},
		{2},
		{3},
	}
	idx := 0

	RunEach(t, tt, func(t *Test, input *testCase) {
		assert.Assert(t, input, should.Resemble(tt[idx]))
		idx++
	})
}

func TestInnerTableImplicit(t *testing.T) {
	t.Parallel()
	// implicit names
	tt := []string{"a", "b", "c"}
	idx := 0

	Run("outer", t, func(t *Test) {
		RunEach(t, tt, func(t *Test, input string) {
			assert.Check(t, input, should.Resemble(tt[idx]))
			idx++
		})
	})
}

func TestInnerTableMember(t *testing.T) {
	t.Parallel()
	// implicit names
	type testCase struct {
		Name string

		Value int64
	}
	tt := []*testCase{
		{"one", 1},
		{"two", 2},
		{"three", 3},
	}
	idx := 0

	Run("outer", t, func(t *Test) {
		RunEach(t, tt, func(t *Test, input *testCase) {
			assert.Assert(t, input, should.Resemble(tt[idx]))
			idx++
		})
	})
}

func TestInnerTableNumeric(t *testing.T) {
	t.Parallel()
	// implicit names
	type testCase struct {
		Value int64
	}
	tt := []*testCase{
		{1},
		{2},
		{3},
	}
	idx := 0

	Run("outer", t, func(t *Test) {
		RunEach(t, tt, func(t *Test, input *testCase) {
			assert.Assert(t, input, should.Resemble(tt[idx]))
			idx++
		})
	})
}
