// Copyright 2025 The LUCI Authors.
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

package errtag

import (
	"fmt"
)

// Tag holds everything necessary to associate values of type T with errors.
//
// Construct this with [Make].
//
// As a compatibility feature, a Tag can currently be used with:
//   - errors.Annotate(err, ...).Tag(<the tag>)
//   - errors.New(err, <the tag>))
//
// However, these usages are NOT recommended, and exactly equivalent to just
// doing `tag.Apply(err)`. At some point in the medium-term future, the
// errors.Annotate construct will be removed entirely and replaced with
// `fmt.Errorf("... %w ...", ...)`.
//
// # Tag keys
//
// Every Tag[T] has a unique description, which is enforced by [Make].
// Default-constructing a Tag will cause all of its methods to panic.
//
// # Default Value
//
// Tags have a default value, which is the zero value of T, but can be changed
// with [Tag.WithDefault].
//
// The default value is used for [Tag.Apply], [Tag.In], [Tag.Value] and
// [Tag.ValueOK].
//
// # Merging
//
// When extracting a Value from an error, Tags do a process called
// 'merging'. Merging happens when an error in the stack
// implements `Unwrap() []error`, and multiple of those wrapped errors contain
// a value for Tag[T]. To provide a cohesive understanding of what the current
// singular value is for such an error, there needs to be some defined way to
// merge or pick one value.
//
// By default Tags include a Merge function which simply picks the
// first value, which has historically been good-enough. However some tag value
// types like status codes may have a concept of a 'worst' value or such. The
// Merge function can be set with [MakeWithMerge].
type Tag[T comparable] struct {
	// key is kept as a pointer to make comparison trivial and fast.
	key *string

	// defaultValue is kept as a pointer to make copying `Tag[T]` in user code
	// cheap. All external facing methods of Tag, however, deal directly with T,
	// not *T.
	defaultValue *T

	merge MergeFn[T]
}

// Is checks to see if this Tag[T] is the same key as `other`.
//
// This does not compare default values of `t` and `other`.
func (t Tag[T]) Is(other Tag[T]) bool {
	return t.key == other.key
}

// check should be called from every method of TagType
//
// Having a nil key is a hard error (it means the user didn't use Make to obtain
// the Tag).
func (t Tag[T]) check() *string {
	if t.key == nil {
		panic(fmt.Errorf("%T has been default-constructed. Use errtag.Make instead.", t))
	}
	return t.key
}

// MergeFn is the type signature of the Merging function that
// [Tag] uses.
//
// This function will only ever be called with len(values) > 1. It may return
// one of the items in `values`, or synthesize an entirely new value.
//
// If this returns `nil`, that will indicate that the Tag's current default
// value should be used.
type MergeFn[T comparable] func(values []*T) *T

// TagType is implemented by all Tag[T] from this package.
//
// This allows [Collect] operate across all Tag[??].
type TagType interface {
	getKey() *string
	findExistingIface(err error) any
}

func (t Tag[T]) getKey() *string {
	t.check()
	return t.key
}

func (t Tag[T]) findExistingIface(err error) any {
	ret := t.findExisting(err)
	if ret == nil { // typed (*T)(nil)
		return nil // untypet any(nil)
	}
	return *ret
}

func (t Tag[T]) findExisting(err error) *T {
	if err == nil {
		return nil
	}

	switch x := err.(type) {
	case *wrappedErr[T]:
		if t.key == x.key {
			return &x.Value
		}
		return t.findExisting(x.Inner)

	case interface{ Unwrap() []error }:
		errs := x.Unwrap()
		if len(errs) == 0 {
			return nil
		}
		vals := make([]*T, 0, len(errs))
		for _, e := range errs {
			val := t.findExisting(e)
			if val != nil {
				vals = append(vals, val)
			}
		}
		if len(vals) == 0 {
			return nil
		}
		if len(vals) == 1 {
			return vals[0]
		}
		return t.merge(vals)

	case interface{ Unwrap() error }:
		return t.findExisting(x.Unwrap())
	}

	return nil
}

// ValueOK retrieves the current value associated with this Tag in the error,
// also indicating if the tag was found at all.
//
// If the tag was not found, returns (<defaultValue>, false).
func (t Tag[T]) ValueOK(err error) (value T, found bool) {
	t.check()
	existing := t.findExisting(err)
	if existing != nil {
		value = *existing
		found = true
	} else {
		value = *t.defaultValue
	}
	return
}

// Value is the same as [Tag.ValueOK], except it ignores `found`.
func (t Tag[T]) Value(err error) (value T) {
	ret, _ := t.ValueOK(err)
	return ret
}

// ApplyValue wraps `err` with a wrappedErr containing the given value.
//
// If `err` is nil, this returns nil.
func (t Tag[T]) ApplyValue(err error, value T) (wrapped error) {
	t.check()
	if err == nil {
		return err
	}
	return &wrappedErr[T]{key: t.key, Inner: err, Value: value}
}

// Apply is shorthand for ApplyValue(err, <defaultValue>).
func (t Tag[T]) Apply(err error) (wrapped error) {
	t.check()
	if err == nil {
		return err
	}
	return &wrappedErr[T]{key: t.key, Inner: err, Value: *t.defaultValue}
}

var _ interface {
	// These are both for compatibility with the errors.Annotate(...).Tag(X) functionality.
	GenerateErrorTagValue() (key, value any)
	Apply(err error) (wrapped error)
} = Tag[bool]{} // pick bool as abritrary T for assertion

// GenerateErrorTagValue allows this tag to be compatible with
// errors.Annotate.Tag.
//
// This is a no-op and just allows this to wrapper to be used in the
// errors.Annotate(...).Tag the function type signature. This should be removed
// when the Annotate pattern is removed from the errors package.
//
// Deprecated: Do not use.
func (t Tag[T]) GenerateErrorTagValue() (key, value any) {
	t.check()
	return nil, nil
}

// In returns true iff the Tag is present in the error AND currently has the
// defaultValue for the tag.
//
// If you want to check the presence of a tag, regardless of value, use
// [Tag.ValueOK].
//
// NOTE: This is almost only ever useful for Tags of type `bool`. However, it is
// so useful for those that it's worth keeping, even though other Tag types
// can't make good use of it.
//
// It is an alias for:
//
//	val, found := t.ValueOK(err)
//	return found && val == <defaultValue>
func (t Tag[T]) In(err error) (existsWithDefault bool) {
	val, found := t.ValueOK(err)
	return found && val == *t.defaultValue
}
