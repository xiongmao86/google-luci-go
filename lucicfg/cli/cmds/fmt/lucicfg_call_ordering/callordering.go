// Copyright 2022 The LUCI Authors.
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

package main

import (
	"fmt"
	"io/ioutil"

	"google.golang.org/protobuf/encoding/protojson"
)

var path = "/usr/local/google/home/rgw/chromium/infra_internal/infra/go/src/go.chromium.org/luci/lucicfg/cli/cmds/fmt/lucicfg_call_ordering/test.lucicfgfmtrc"

func main() {
	fmt.Println("MAIN FUNXTION")
	var file, _ = ioutil.ReadFile(path)
	luci := LucicfgFmtConfig{
		ArgumentNameOrdering: []string{
			"test.123",
		},
	}

	protojson.Unmarshal(file, luci.ProtoReflect().Interface())

	fmt.Println(luci)
}
