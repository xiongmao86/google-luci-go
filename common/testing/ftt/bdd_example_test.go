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

package bdd_test

import (
	"testing"

	"github.com/smarty/assertions/should"
	"go.chromium.org/luci/common/testing/bdd"
)

func TestConvey(t *testing.T) {
	t.Parallel()

	order := []string{}

	bdd.ConveyNow("root", t, func(t *bdd.Test) {
		order = append(order, "ROOT:"+t.Name())

		t.ConveyNow("something", func(t *bdd.Test) {
			order = append(order, "SOMETHING:"+t.Name())

			bdd.ConveyEachNow(t, []string{"a", "b", "c"}, func(t *bdd.Test, s string) {
				order = append(order, "TABLE:"+t.Name())
			})

			type tStruct struct {
				// only Name needs to be exported
				Name string

				value string
			}
			var tt = []tStruct{
				{Name: "cool", value: "data1"},
				{Name: "beans", value: "data2"},
			}

			bdd.ConveyEachNow(t, tt, func(t *bdd.Test, s tStruct) {
				order = append(order, "TABLE[value:"+s.value+"]:"+t.Name())
			})
		})

		t.ConveyNow("else", func(t *bdd.Test) {
			order = append(order, "ELSE:"+t.Name())
		})
	})

	bdd.ConveyNow("root2", t, func(t *bdd.Test) {
		order = append(order, "ROOT2:"+t.Name())

		t.Convey("bonus suite", func(t *bdd.Test) {
			order = append(order, "BONUS:"+t.Name())
		})
	})

	expect := []string{
		"ROOT:TestConvey/root",

		"ROOT:TestConvey/root/something",
		"SOMETHING:TestConvey/root/something",

		"ROOT:TestConvey/root/something/a",
		"SOMETHING:TestConvey/root/something/a",
		"TABLE:TestConvey/root/something/a",

		"ROOT:TestConvey/root/something/b",
		"SOMETHING:TestConvey/root/something/b",
		"TABLE:TestConvey/root/something/b",

		"ROOT:TestConvey/root/something/c",
		"SOMETHING:TestConvey/root/something/c",
		"TABLE:TestConvey/root/something/c",

		"ROOT:TestConvey/root/something/cool",
		"SOMETHING:TestConvey/root/something/cool",
		"TABLE[value:data1]:TestConvey/root/something/cool",

		"ROOT:TestConvey/root/something/beans",
		"SOMETHING:TestConvey/root/something/beans",
		"TABLE[value:data2]:TestConvey/root/something/beans",

		"ROOT:TestConvey/root/else",
		"ELSE:TestConvey/root/else",

		"ROOT2:TestConvey/root2",

		"ROOT2:TestConvey/root2/bonus_suite",
		"BONUS:TestConvey/root2/bonus_suite",
	}

	if msg := should.Resemble(order, expect); msg != "" {
		t.Error(msg)
	}
}
