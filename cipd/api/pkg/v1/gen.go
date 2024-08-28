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

// Package pkg contains a non-authoritative proto equivalent of the historical
// "version 1" of the the CIPD package manifest format.
//
// This proto can ONLY be used for READING CIPD package manifests of version
// 1 and 1.1. Writing a manifest using this proto and the JSONPB encoding will
// produce a syntactically correct JSONPB which is incompatible by CIPD clients
// capable of reading or writing version 1 or 1.1 manifests.
//
// The authoriatative serialization of version 1 manifests was in
// go.chromium.org/luci/cipd/client/cipd/pkg, where the source of truth was a Go
// struct `Manifest` encoded directly with "encoding/json".
package pkg
