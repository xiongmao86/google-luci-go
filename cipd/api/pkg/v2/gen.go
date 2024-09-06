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

//go:generate cproto

// Package pkg contains a authoritative proto for "version 2" of the the CIPD
// package manifest format.
//
// Encoding notes:
//   - Fields must be emitted in index-order (which is the current default for
//     the Go protobuf implementation). In particular, the format_version field
//     must come first in the serialized object.
//   - The current Go protobuf implementation inserts non-deterministic space
//     characters into the JSONPB output. Encoders of the CIPD manifest SHOULD fix
//     these by using "encoding/json".Compact on the JSONPB.
package pkg
