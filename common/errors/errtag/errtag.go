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

// Package errtag provides functionality to add metadata (tag+value pairs) to
// errors without affecting either their queryability (via errors.Is or
// errors.As) or their rendering.
//
// Example:
//
//	type Flavor int
//
//	const (
//		Bland Flavor = iota
//		Sweet
//		Salty
//		Savory
//		Sour
//	)
//
//	var FlavorTag = errtag.Make("holds the flavor of the error", Bland)
//
//	func something() error {
//		var err error
//		...
//		return FlavorTag.SetValue(err, Savory)
//	}
//
//	func otherFunc() {
//		err := something()
//		if flav, _ := FlavorTag.GetValue(err); flav == Savory {
//			...
//		}
//	}
package errtag

import "errors"

type wrappedErr[T any] struct {
	key   *string
	Inner error
	Value T
}

// Error implements the `error` interface and simply returns the string form of
// the wrappedErr error.
func (w *wrappedErr[T]) Error() string { return w.Inner.Error() }

// Unwrap implements the errors.Unwrap interface and returns the wrappedErr error.
func (w *wrappedErr[T]) Unwrap() error { return w.Inner }

// Is returns true iff `target` is a wrappedErr[T] with the same key (i.e. created
// from the same [Wrapper] returned by [Make]).
func (w *wrappedErr[T]) Is(target error) bool {
	werr, ok := target.(*wrappedErr[T])
	return ok && werr.key == w.key
}

// Tag is a process-unique key which allows you to set/read values of type
// T associated with this Tag from any error.
//
// Construct this with [Make] or [MakeBool].
//
// As a compatibility feature, a Tag can currently be used with:
//   - errors.Annotate(err, ...).Tag(<the tag>)
//   - errors.New(err, <the tag>))
//
// However, these usages are NOT recommended, and exactly equivalent to just
// doing `tag.Apply(err)`. At some point in the medium-term future, the
// errors.Annotate construct will be removed entirely and replaced with
// `fmt.Errorf("... %w ...", ...)`.
type Tag[T comparable] struct {
	key          *string
	defaultValue T
}

// Make creates a new Tag with a default value.
//
// The default value is used for [Tag.Apply], [Tag.In] and [Tag.GetValue].
//
// Example:
//
//	var StoryTag = Make("adds a story to the error", "")
//
//	func something() error {
//		...
//		return StoryTag.SetValue(..., "this little piggy went to market")
//	}
//
//	func otherFunc() {
//		if err := something(); err != nil {
//		  if story, _ := StoryTag.GetValue(err); story != "" {
//		    fmt.Println("Story of the error:", story)
//		  }
//		  panic(err)
//		}
func Make[T comparable](description string, defaultValue T) Tag[T] {
	return Tag[T]{&description, defaultValue}
}

// MakeBool creates a new [Tag][bool] with the default `true`, which is almost
// always what you want for boolean tags.
//
// Example:
//
//	var IsFatalTag = MakeBool("indicates the error is fatal")
//
//	func something() error {
//		...
//		// Marks the returned error as IsFatalTag `true`.
//		return IsFatalTag.Apply(...)
//	}
func MakeBool(description string) Tag[bool] {
	return Make(description, true)
}

// SetValue wraps `err` with a wrappedErr containing the given value.
//
// If `err` is nil, this returns nil.
func (t Tag[T]) SetValue(err error, value T) error {
	if err == nil {
		return err
	}
	return &wrappedErr[T]{key: t.key, Inner: err, Value: value}
}

// GetValue retrieves the current value associated with this Tag in the error,
// also indicating if the tag was found at all.
//
// If the tag was not found, returns (<defaultValue>, false).
func (t Tag[T]) GetValue(err error) (value T, found bool) {
	wrapped := t.findExisting(err)
	if wrapped != nil {
		value = wrapped.Value
		found = true
	} else {
		value = t.defaultValue
	}
	return
}

// Value is the same as [Tag.GetValue], except it ignores `found`.
func (t Tag[T]) Value(err error) (value T) {
	ret, _ := t.GetValue(err)
	return ret
}

func (t Tag[T]) findExisting(err error) *wrappedErr[T] {
	if err == nil {
		return nil
	}
	wrapped := &wrappedErr[T]{}
	if errors.As(err, &wrapped) {
		// Errors.As will always return the outermost *wrappedErr[T] - if they key
		// doesn't match then we need to keep digging.
		if wrapped.key != t.key {
			return t.findExisting(wrapped.Inner)
		}
		return wrapped
	}
	return nil
}

// Apply is shorthand for SetValue(err, <defaultValue>).
func (t Tag[T]) Apply(err error) (wrapped error) {
	return t.SetValue(err, t.defaultValue)
}

var _ interface {
	// These are both for compatibility with the errors.Annotate(...).Tag(X) functionality.
	GenerateErrorTagValue() (key, value any)
	Apply(err error) (wrapped error)
} = Tag[bool]{}

// GenerateErrorTagValue allows this tag to be compatible with
// errors.Annotate.Tag.
//
// This is a no-op and just allows this to wrapper to be used in the
// errors.Annotate(...).Tag the function type signature. This should be removed
// when the Annotate pattern is removed from the errors package.
//
// Deprecated: Do not use.
func (t Tag[T]) GenerateErrorTagValue() (key, value any) { return nil, nil }

// In returns true iff the Tag is present in the error AND currently has the
// defaultValue for the tag.
//
// This is almost only ever useful for Tags of type bool (e.g. created by
// MakeBool). However, it is so useful for those that it's worth keeping, even
// though other Tag types can't make good use of it.
//
// It is an alias for:
//
//	val, found := t.GetValue(err)
//	return found && val == <defaultValue>
func (t Tag[T]) In(err error) bool {
	val, found := t.GetValue(err)
	return found && val == t.defaultValue
}

// With returns a variant of this Tag with a different default (for [Apply],
// etc.).
func (t Tag[T]) With(newDefault T) Tag[T] {
	return Tag[T]{t.key, newDefault}
}
