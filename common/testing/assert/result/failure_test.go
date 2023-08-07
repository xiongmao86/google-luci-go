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

package result

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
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

func TestFailureRender_nocomparison(t *testing.T) {
	t.Parallel()
	lines := (&Failure{}).Render("", nil)
	expectLines(t, lines, []string{
		"UNKNOWN COMPARISON FAILED",
	})
}

func TestFailureRender_comparison(t *testing.T) {
	t.Parallel()
	lines := (&Failure{
		Comparison: "should.Equal",
	}).Render("", nil)
	expectLines(t, lines, []string{
		"should.Equal FAILED",
	})
}

func TestFailureRender_reason(t *testing.T) {
	t.Parallel()
	lines := (&Failure{
		Comparison: "should.Equal",
		Because:    "the stuff didn't line up",
	}).Render("", nil)
	expectLines(t, lines, []string{
		"should.Equal FAILED",
		"  Because: the stuff didn't line up",
	})
}

func TestFailureRender_expectedSimpleInt(t *testing.T) {
	t.Parallel()
	lines := (&Failure{
		Comparison: "should.Equal",
		Expected:   10,
	}).Render("", 100)
	expectLines(t, lines, []string{
		"should.Equal FAILED",
		"  Diff (actual != expected): 100 != 10",
	})
}

func TestFailureRender_expectedSimpleString(t *testing.T) {
	t.Parallel()
	lines := (&Failure{
		Comparison: "should.Equal",
		Expected:   "hi",
	}).Render("", "hello")
	expectLines(t, lines, []string{
		"should.Equal FAILED",
		`  Diff (actual != expected): "hello" != "hi"`,
	})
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

func TestFailureRender_expectedStruct(t *testing.T) {
	t.Parallel()
	lines := (&Failure{
		Comparison: "should.Equal",
		Expected: testStruct{
			A: 42,
			B: "the answer",
		},
	}).Render("", testStruct{
		A: 29,
		B: "hello",
	})
	filterNbsp(lines)
	expectLines(t, lines, []string{
		"should.Equal FAILED",
		"  Diff (-actual, +expected):",
		"  |   result.testStruct{",
		"  | - \tA: 29,",
		"  | + \tA: 42,",
		"  | - \tB: \"hello\",",
		"  | + \tB: \"the answer\",",
		"  |   }",
	})
}

func TestFailureRender_expectedStringSlice(t *testing.T) {
	t.Parallel()
	lines := (&Failure{
		Comparison: "should.Equal",
		Expected: []string{
			"this", "is", "a", "test", "test", "test", "test", "test", "test", "test",
		},
	}).Render("", []string{
		"this", "the", "is", "a", "test", "test", "test", "test", "test", "test", "test",
	})
	filterNbsp(lines)
	expectLines(t, lines, []string{
		"should.Equal FAILED",
		"  Diff (-actual, +expected):",
		"  |   []string{",
		"  |   \t\"this\",",
		"  | - \t\"the\",",
		"  |   \t\"is\",",
		"  |   \t\"a\",",
		"  |   \t... // 7 identical elements",
		"  |   }",
	})
}

type secretStruct struct {
	internal string
}

func TestFailureRender_expectedTransformable(t *testing.T) {
	t.Parallel()
	lines := (&Failure{
		Comparison: "should.Equal",
		Expected:   secretStruct{"hidden"},
		Cmpopts: []cmp.Option{
			cmp.Transformer("secretStruct", func(s secretStruct) map[string]string {
				return map[string]string{
					"internal": s.internal,
				}
			}),
		},
	}).Render("", secretStruct{"actual"})
	filterNbsp(lines)
	dump(t, lines)
	expectLines(t, lines, []string{
		"should.Equal FAILED",
		"  Diff (-actual, +expected):",
		"  |   result.secretStruct(Inverse(secretStruct, map[string]string{",
		"  | - \t\"internal\": \"actual\",",
		"  | + \t\"internal\": \"hidden\",",
		"  |   }))",
	})
}

func TestFailureRender_expectedLongString(t *testing.T) {
	t.Parallel()
	lines := (&Failure{
		Comparison: "should.Equal",
		Expected:   "yololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololo",
	}).Render("", "yololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololololomeeplolololololololololo")
	filterNbsp(lines)
	dump(t, lines)
	expectLines(t, lines, []string{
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
	})

}
