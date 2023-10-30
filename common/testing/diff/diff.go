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

// Package diff is a strictly typed wrapper around cmp.Diff.
package diff

import (
	"encoding/json"

	"github.com/google/go-cmp/cmp"
)

// Diff is just like cmp.Diff but it forces got and want to have the time type.
//
// This will result in more informative compile-time errors.
func Diff[T any](got T, want T, opts ...cmp.Option) string {
	return cmp.Diff(got, want, opts...)
}

// DiffJSON takes two things, marshals them to JSON, and then compares them.
//
// cmp.Diff works well with line-oriented diffs, so we use two spaces for indentation.
func DiffJSON[T any](got T, want T, opts ...cmp.Option) string {
	gotJSON, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		panic(err)
	}
	wantJSON, err := json.MarshalIndent(want, "", "  ")
	if err != nil {
		panic(err)
	}
	return cmp.Diff(gotJSON, wantJSON, opts...)
}
