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

// Package properties encapsulates all logic and data structures for
// manipulating the input and output properties of a LUCI Build.
//
// LUCI Build input and output properties are proto Struct objects (effectively
// JSON objects). As such, they have very little type/schema information, and
// are cumbersome to directly manipulate/interact with.
//
// Additionally, both reads and writes to the property values must be
// synchronized within the process and ideally be type-safe (e.g. to prevent
// manipulating properties in ways which change their schema from one area of
// the program to another - say a key which is sometimes an number and sometimes
// a list).
//
// This package provides:
//   - transparent, type-safe methods for reading and writing property data
//     to/from proto Message classes as well as Go structs.
//   - Goroutine-safe manipulation and sending support.
//   - Ability to instantiate `properties` in Context apart from an entire LUCI
//     Build, meaning that code can interact with properties for input and output
//     without any other LUCI/luciexe mechanisms (highly useful for tests).
//
// # Data Model
//
// Logically input and output `properties` exist as single JSON objects. This
// package divides that object into multiple type-safe regions via a Registry.
// If you are using this with the `go.chromium.org/luci/luciexe/build` library,
// see the exported symbol `build.Properties`.
//
// The form of the top-level JSON object is described by either a proto.Message
// or a Go struct, and then zero or more of the top-level keys in this JSON
// object can be described by either proto.Messages or Go structs.
//
// For example:
//
//	{
//	  "some_key": 100,
//	  "other key": {
//	     "sub": "hello"
//	  },
//	  "another": { "lst": [1, 2, 3] }
//	}
//
// Could be broken into:
//
//	message TopLevel {
//		int some_key = 1;
//	}
//
//	type OtherStruct struct {  // registered to "other key"
//	  Sub string `json:"sub"`
//	}
//
//	message Another {  // registered to "another"
//	  repeated int lst = 1;
//	}
//
// # Proto vs Go struct/JSON
//
// Protos have the advantage that they can be generated for any language and are
// logically independent of the Go program source. This means that other
// programs can safely interact (write input properties, read output properties)
// with this Go program without needing to share source with this program.
//
// However, protos can be cumbersome to generate (though the `cproto` helper in
// LUCI makes this much easier to manage) vs 'just' Go structs, and sometimes
// you really do just need something quick.
//
// Think carefully about how your property messages will be used, how migrating
// from one format to another could be painful, etc. before picking one. If you
// are unsure, I would recommend to just use a Proto message.
package properties
