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

import "errors"

type WrappedErr[T any] struct {
	key   *string
	Inner error
	Value T
}

// Error implements the `error` interface and simply returns the string form of
// the WrappedErr error.
func (w *WrappedErr[T]) Error() string { return w.Inner.Error() }

// Unwrap implements the errors.Unwrap interface and returns the WrappedErr error.
func (w *WrappedErr[T]) Unwrap() error { return w.Inner }

// Is returns true iff `target` is a WrappedErr[T] with the same key (i.e. created
// from the same [Wrapper] returned by [Make]).
func (w *WrappedErr[T]) Is(target error) bool {
	werr, ok := target.(*WrappedErr[T])
	return ok && werr.key == w.key
}

type Tag[T comparable] struct {
	key          *string
	defaultValue T
}

// Make creates a new Tag with a default value used for `Apply` and `In`.
func Make[T comparable](description string, defaultValue T) Tag[T] {
	return Tag[T]{&description, defaultValue}
}

// MakeBool creates a new Tag[bool] with the default `true`, which is almost
// always what you want for boolean tags.
func MakeBool(description string) Tag[bool] {
	return Tag[bool]{&description, true}
}

// SetValue wraps `err` with a WrappedErr containing the given value.
//
// If `err` is nil, this returns nil.
func (t Tag[T]) SetValue(err error, value T) error {
	if err == nil {
		return err
	}
	return &WrappedErr[T]{key: t.key, Inner: err, Value: value}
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

func (t Tag[T]) findExisting(err error) *WrappedErr[T] {
	if err == nil {
		return nil
	}
	wrapped := &WrappedErr[T]{}
	if errors.As(err, &wrapped) {
		// Errors.As will always return the outermost *WrappedErr[T] - if they key
		// doesn't match then we need to keep digging.
		if wrapped.key != t.key {
			return t.findExisting(wrapped.Inner)
		}
		return wrapped
	}
	return nil
}

// Apply is an alias for SetValue(err, <defaultValue>).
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

// In is an alias for:
//
//	val, found := t.GetValue(err)
//	return found && val == <defaultValue>
func (t Tag[T]) In(err error) bool {
	val, found := t.GetValue(err)
	return found && val == t.defaultValue
}
