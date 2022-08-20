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

package luatest

import (
	"os"
	"path/filepath"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	gLua "github.com/yuin/gopher-lua"
)

func TestLua(t *testing.T) {
	// gopher-lua doesn't implement os.date correctly, so having this unset
	// results in a crash.
	os.Setenv("LUAUNIT_DATEFMT", "%x-%X")

	matches, err := filepath.Glob("*.lua")
	if err != nil {
		t.Fatalf("could not glob: %s", err)
	}
	if len(matches) == 0 {
		t.Fatal("found no lua tests")
	}

	Convey(`gLua`, t, func() {
		for _, filename := range matches {
			Convey(filename, func() {
				L := gLua.NewState(gLua.Options{})
				defer L.Close()

				So(L.DoFile(filename), ShouldBeNil)

				SoMsg("luaunit tests failed", L.CheckInt(1), ShouldEqual, 0)
			})
		}
	})
}
