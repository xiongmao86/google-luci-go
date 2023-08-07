package convey

import (
	"testing"
)

func TestTopLevelTableImplicit(t *testing.T) {
	// implicit names
	tt := []string{"a", "b", "c"}
	idx := 0

	ConveyEachNow(t, tt, func(t *Test, input string) {
		t.So(input, shouldResemble, tt[idx])
		idx++
	})
}

func TestTopLevelTableMember(t *testing.T) {
	// implicit names
	type testCase struct {
		Name string

		Value int64
	}
	tt := []*testCase{
		{"one", 1},
		{"two", 2},
		{"three", 3},
	}
	idx := 0

	ConveyEachNow(t, tt, func(t *Test, input *testCase) {
		t.So(input, shouldResemble, tt[idx])
		idx++
	})
}

func TestTopLevelTableNumeric(t *testing.T) {
	// implicit names
	type testCase struct {
		Value int64
	}
	tt := []*testCase{
		{1},
		{2},
		{3},
	}
	idx := 0

	ConveyEachNow(t, tt, func(t *Test, input *testCase) {
		t.So(input, shouldResemble, tt[idx])
		idx++
	})
}

func TestTopLevelMap(t *testing.T) {
	// implicit names
	tt := map[string]string{"a": "a", "b": "b", "c": "c"}

	ConveyMapNow(t, tt, func(t *Test, input string) {
		t.So(t.Name(), shouldEndWith, "/"+input)
	})
}

func TestInnerTableImplicit(t *testing.T) {
	// implicit names
	tt := []string{"a", "b", "c"}
	idx := 0

	ConveyNow("outer", t, func(t *Test) {
		ConveyEachNow(t, tt, func(t *Test, input string) {
			t.So(input, shouldResemble, tt[idx])
			idx++
		})
	})
}

func TestInnerTableMember(t *testing.T) {
	// implicit names
	type testCase struct {
		Name string

		Value int64
	}
	tt := []*testCase{
		{"one", 1},
		{"two", 2},
		{"three", 3},
	}
	idx := 0

	ConveyNow("outer", t, func(t *Test) {
		ConveyEachNow(t, tt, func(t *Test, input *testCase) {
			t.So(input, shouldResemble, tt[idx])
			idx++
		})
	})
}

func TestInnerTableNumeric(t *testing.T) {
	// implicit names
	type testCase struct {
		Value int64
	}
	tt := []*testCase{
		{1},
		{2},
		{3},
	}
	idx := 0

	ConveyNow("outer", t, func(t *Test) {
		ConveyEachNow(t, tt, func(t *Test, input *testCase) {
			t.So(input, shouldResemble, tt[idx])
			idx++
		})
	})
}

func TestInnerMap(t *testing.T) {
	// implicit names
	tt := map[string]string{"a": "a", "b": "b", "c": "c"}

	ConveyNow("outer", t, func(t *Test) {
		ConveyMapNow(t, tt, func(t *Test, input string) {
			t.So(t.Name(), shouldEndWith, "/"+input)
		})
	})
}
