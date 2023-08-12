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

package result_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"go.chromium.org/luci/common/testing/assert/result"
)

func expectLines(t testing.TB, actual, lines []string) {
	t.Helper()
	if len(actual) != len(lines) {
		t.Logf("actual: %q", actual)
		t.Logf("lines: %q", lines)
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

func testRender(t *testing.T) {
	t.Parallel()
	type tcase struct {
		name   string
		r      *result.Result
		expect []string
	}
	cases := []tcase{
		{
			"basic",
			result.New("should.Equal"),
			[]string{
				"should.Equal FAILED",
			},
		},

		{
			"because",
			result.New("should.Equal").Because("the stuff didn't line up"),
			[]string{
				"should.Equal FAILED",
				"  Because: the stuff didn't line up",
			},
		},

		{
			"expectedSimpleInt",
			result.New("should.Equal").Diff(100, 10),
			[]string{
				"should.Equal FAILED",
				"  Diff (actual != expected): 100 != 10",
			},
		},

		{
			"expectedSimpleString",
			result.New("should.Equal").Diff("hello", "hi"),
			[]string{
				"should.Equal FAILED",
				`  Diff (actual != expected): "hello" != "hi"`,
			},
		},

		{
			"expectedStruct",
			result.New("should.Equal").Diff(
				testStruct{29, "hello"},
				testStruct{42, "the answer"},
			),
			[]string{
				"should.Equal FAILED",
				"  Diff (-actual, +expected):",
				"  |   result_test.testStruct{",
				"  | - \tA: 29,",
				"  | + \tA: 42,",
				"  | - \tB: \"hello\",",
				"  | + \tB: \"the answer\",",
				"  |   }",
			},
		},

		{
			"expectedStringSlice",
			result.New("should.Equal").Diff(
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
			result.New("should.Equal").Diff(secretStruct{"actual"}, secretStruct{"hidden"}, secretStructTransformer),
			[]string{
				"should.Equal FAILED",
				"  Diff (-actual, +expected):",
				"  |   result_test.secretStruct(Inverse(secretStruct, map[string]string{",
				"  | - \t\"internal\": \"actual\",",
				"  | + \t\"internal\": \"hidden\",",
				"  |   }))",
			},
		},

		{
			"expectedLongString",
			result.New("should.Equal").Diff(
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
