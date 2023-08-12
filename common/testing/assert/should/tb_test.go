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

package should_test

import (
	"fmt"
	"regexp"
	"strings"
)

var pointerRE = regexp.MustCompile("0xc[[:xdigit:]]*")

type tbType struct {
	curCheck      int
	needPrintPass bool

	curPointer    int
	pointerFilter map[string]int
}

func (tb *tbType) Helper() {
	if tb.needPrintPass {
		fmt.Println("PASS")
	}
	tb.curCheck++
	fmt.Printf("Check #%d ", tb.curCheck)
	if !tb.needPrintPass {
		tb.needPrintPass = true
	}
}

// removes non printable characters; go-cmp uses a randomized output which
// sometimes includes non-breaking spaces to avoid programs relying on the
// output being deterministic.
//
// We strip them here so we can have a hope of writing a test. If these tests
// break due to cmp formatting changes, we will just update them.
func filterNbsp(line string) string {
	return strings.Map(func(r rune) rune {
		if r == '\u00a0' {
			return ' '
		}
		return r
	}, line)
}

func (tb *tbType) Log(args ...any) {
	var bld strings.Builder
	for i, arg := range args {
		if i > 0 {
			bld.WriteString(" ")
		}
		line := filterNbsp(fmt.Sprint(arg))
		bld.WriteString(pointerRE.ReplaceAllStringFunc(line, func(s string) string {
			ptrVal, ok := tb.pointerFilter[s]
			if !ok {
				tb.curPointer++
				ptrVal = tb.curPointer
				tb.pointerFilter[s] = ptrVal
			}
			return fmt.Sprintf("0xc%09x", ptrVal)
		}))
	}

	fmt.Println(bld.String())
}
func (tb *tbType) Fail() {
	tb.needPrintPass = false
}
func (tb *tbType) FailNow() {
	tb.needPrintPass = false
}

// To make the output a bit clearer we use this fakeTestingTB which will print
// `Check #XX PASS` for assertions that pass, and `Check #XX <normal assertion
// ouptut>` for assertions which fail.
func fakeTestingTB() (tb *tbType, closer func()) {
	tb = &tbType{
		pointerFilter: map[string]int{},
	}
	return tb, func() {
		if tb.needPrintPass {
			fmt.Println("PASS")
		}
	}
}
