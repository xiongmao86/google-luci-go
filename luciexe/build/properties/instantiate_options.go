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

package properties

import (
	"fmt"
	"os"

	"google.golang.org/protobuf/types/known/structpb"
)

type InstantiateOption func(*instantiateOptions)

func InstOptNotify(cb func(version int64)) InstantiateOption {
	if cb == nil {
		return func(io *instantiateOptions) {}
	}

	return func(io *instantiateOptions) {
		io.notifyFuncs = append(io.notifyFuncs, cb)
	}
}

func InstOptInitialState(st *structpb.Struct) InstantiateOption {
	if st == nil {
		return func(io *instantiateOptions) {}
	}

	return func(io *instantiateOptions) {
		if io.initialState != nil {
			fmt.Fprintln(
				os.Stderr, "go.chromium.org/luci/luciexe/build/properties.InstOptInitialState - OVERWRITE")
		}
		io.initialState = st
	}
}

func InstOptIgnoreLeftoverFields() InstantiateOption {
	return func(io *instantiateOptions) {
		io.leftoverFields = ignoreUnknownFields
	}
}

type instantiateOptions struct {
	notifyFuncs    []func(version int64)
	initialState   *structpb.Struct
	leftoverFields unknownFieldSetting
}

func loadInstOpts(opts []InstantiateOption) instantiateOptions {
	var ret instantiateOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&ret)
		}
	}
	return ret
}
