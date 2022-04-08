package main

import "testing"

func TestGetProcessKind(t *testing.T) {
	for _, test := range []struct {
		in   []string
		want string
	}{
		{
			in:   []string{"clang++", "a.c"},
			want: "clang++",
		},
		{
			in:   []string{"python3", "generate_bindings.py"},
			want: "python3 generate_bindings.py",
		},
		{
			in:   []string{"java", "-jar", "compiler.jar"},
			want: "java compiler.jar",
		},
	} {
		if got := getProcessKind(test.in); got != test.want {
			t.Errorf("failed with %s: got %s, want %s", test.in, got, test.want)
		}
	}
}
