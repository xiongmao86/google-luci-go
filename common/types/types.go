// Copyright 2024 The LUCI Authors.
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

// Types contains helpful types for communicating intent to readers.
package types

// Nonnull is an unchecked non-null pointer.
//
// It is intended to be used at function boundaries to indicate that it is the
// caller's responsibility to provide a non-null pointer
type Nonnull[T any] *T


// Nullable a possibly-null pointer.
//
// This function is intended to be used at function boundaries to indicate that
// a nil pointer is explicitly allowed here.
type Nullable[T any] *T
