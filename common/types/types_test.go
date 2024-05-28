package types

import (
	"testing"
)

func isNull(a *int) bool {
	return a == nil
}

// Check that we can use a Nonnull[T] like a *T.
func TestNonnull(t *testing.T) {
	t.Parallel()
	a := 4
	isNull(&a)
	aPtr := Nonnull[int](&a)
	_ = *aPtr
}

// Check that we can use a Nullable[T] like a *T.
func TestNullable(t *testing.T) {
	t.Parallel()
	a := 4
	isNull(&a)
	aPtr := Nullable[int](&a)
	_ = *aPtr
}
