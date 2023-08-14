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

package assertimpl_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"go.chromium.org/luci/common/testing/assert/assertimpl"
)

func expectLines(t testing.TB, actual, lines []string) {
	t.Helper()
	if len(actual) != len(lines) {
		t.Logf("actual: %q", actual)
		t.Logf("lines : %q", lines)
		t.Fatalf("Wrong line count %d != %d", len(actual), len(lines))
	}
	for i := range actual {
		if actual[i] != lines[i] {
			t.Errorf("lines[%d]: %q != %q", i, actual[i], lines[i])
		}
	}
}

func dump(t testing.TB, lines []string) {
	t.Helper()
	for _, line := range lines {
		t.Log(line)
	}
}

type testStruct struct {
	A int
	B string
}

// removes non printable characters; go-cmp uses a randomized output which
// sometimes includes non-breaking spaces to avoid programs relying on the
// output being deterministic.
//
// We strip them here so we can have a hope of writing a test. If these tests
// break due to cmp formatting changes, we will just update them.
func filterNbsp(lines []string) {
	for i, line := range lines {
		lines[i] = strings.Map(func(r rune) rune {
			if r == '\u00a0' {
				return ' '
			}
			return r
		}, line)
	}
}

type secretStruct struct {
	internal string
}

var secretStructTransformer = cmp.Transformer("secretStruct", func(s secretStruct) map[string]string {
	return map[string]string{
		"internal": s.internal,
	}
})

func TestRender(t *testing.T) {
	type tcase struct {
		name   string
		r      *assertimpl.Result
		expect []string
	}
	cases := []tcase{
		{
			"nil",
			nil,
			nil,
		},

		{
			"basic",
			assertimpl.NewResult("should.Equal"),
			[]string{
				"should.Equal FAILED",
			},
		},

		{
			"because",
			assertimpl.NewResult("should.Equal").Because("the stuff didn't line up"),
			[]string{
				"should.Equal FAILED",
				"  Because: the stuff didn't line up",
			},
		},

		{
			"expectedSimpleInt",
			assertimpl.NewResult("should.Equal").SetDiff(100, 10),
			[]string{
				"should.Equal FAILED",
				"  Diff (actual != expected): 100 != 10",
			},
		},

		{
			"expectedSimpleString",
			assertimpl.NewResult("should.Equal").SetDiff("hello", "hi"),
			[]string{
				"should.Equal FAILED",
				`  Diff (actual != expected): "hello" != "hi"`,
			},
		},

		{
			"expectedStruct",
			assertimpl.NewResult("should.Equal").SetDiff(
				testStruct{29, "hello"},
				testStruct{42, "the answer"},
			),
			[]string{
				"should.Equal FAILED",
				"  Diff (-actual, +expected):",
				"  |   assertimpl_test.testStruct{",
				"  | - \tA: 29,",
				"  | + \tA: 42,",
				"  | - \tB: \"hello\",",
				"  | + \tB: \"the answer\",",
				"  |   }",
			},
		},

		{
			"expectedStringSlice",
			assertimpl.NewResult("should.Equal").SetDiff(
				[]string{
					"this", "the", "is", "a", "test", "test", "test", "test", "test", "test", "test",
				},
				[]string{
					"this", "is", "a", "test", "test", "test", "test", "test", "test", "test",
				},
			),
			[]string{
				"should.Equal FAILED",
				"  Diff (-actual, +expected):",
				"  |   []string{",
				"  |   \t\"this\",",
				"  | - \t\"the\",",
				"  |   \t\"is\",",
				"  |   \t\"a\",",
				"  |   \t... // 7 identical elements",
				"  |   }",
			},
		},

		{
			"expectedTransformable",
			assertimpl.NewResult("should.Equal").SetDiff(secretStruct{"actual"}, secretStruct{"hidden"}, secretStructTransformer),
			[]string{
				"should.Equal FAILED",
				"  Diff (-actual, +expected):",
				"  |   assertimpl_test.secretStruct(Inverse(secretStruct, map[string]string{",
				"  | - \t\"internal\": \"actual\",",
				"  | + \t\"internal\": \"hidden\",",
				"  |   }))",
			},
		},

		{
			"expectedLongString",
			assertimpl.NewResult("should.Equal").SetDiff(
				"yololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololomeeplolololololololololo",
				"yololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololo",
			),
			[]string{
				"should.Equal FAILED",
				"  Diff (-actual, +expected):",
				"  |   strings.Join({",
				"  |   \t\"yolololololololololololololololololololololololololololololololo\",",
				"  |   \t\"lolololololololololololololololololololololololololololololololo\",",
				"  |   \t\"lololololo\",",
				"  | - \t\"meep\",",
				"  | + \t\"lolo\",",
				"  |   \t\"lolololololololololo\",",
				"  |   }, \"\")",
			},
		},

		{
			"resetDiff",
			assertimpl.NewResult("should.Equal").SetDiff(100, 200).SetRawDiff(nil, false),
			[]string{
				"should.Equal FAILED",
			},
		},

		{
			"diffLabels",
			assertimpl.NewResult("should.Contain").
				SetDiff("ham", "spam spam eggs and spam").
				SetDiffHintNames("actual", "expected", "not in"),
			[]string{
				"should.Contain FAILED",
				`  Diff (actual not in expected): "ham" not in "spam spam eggs and spam"`,
			},
		},

		{
			"actualObject",
			assertimpl.NewResult("should.Equal").Actual([]string{"neat", "beans"}),
			[]string{
				"should.Equal FAILED",
				`  Actual: []string{"neat", "beans"}`,
			},
		},

		{
			"typedAssertion",
			assertimpl.NewResult("should.Equal", reflect.TypeOf(100)),
			[]string{
				"should.Equal[int] FAILED",
			},
		},

		{
			"typedAssertionNil",
			assertimpl.NewResult("should.Equal", nil),
			[]string{
				"should.Equal[nil] FAILED",
			},
		},

		{
			"typedAssertionAny",
			assertimpl.NewResult("should.Equal", reflect.TypeOf([]any{}).Elem()),
			[]string{
				"should.Equal[any] FAILED",
			},
		},

		{
			"longValue",
			assertimpl.NewResult("should.Equal").Actualf(
				"yololololololololololololololololololololo\n" +
					"yololololololololololololololololololololo\n" +
					"yololololololololololololololololololololo\n\n\n\n" +
					"yololololololololololololololololololololo\n",
			),
			[]string{
				"should.Equal FAILED",
				"  Actual:",
				"  | yololololololololololololololololololololo",
				"  | yololololololololololololololololololololo",
				"  | yololololololololololololololololololololo",
				"  |",
				"  | yololololololololololololololololololololo",
			},
		},

		{
			"formatValue",
			assertimpl.NewResult("should.Equal").Expectedf("carefully crafted %T", 1.0),
			[]string{
				"should.Equal FAILED",
				"  Expected: carefully crafted float64",
			},
		},

		{
			"emptyBecause",
			assertimpl.NewResult("should.Equal").Because(""),
			[]string{
				"should.Equal FAILED",
			},
		},
	}

	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			lines := c.r.Render()
			filterNbsp(lines)
			expectLines(t, lines, c.expect)
		})
	}
}
