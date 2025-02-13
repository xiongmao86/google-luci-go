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
	"runtime"
	"sync"
)

// descriptions holds the description => file:lineno of where it was originaly
// registered.
var descriptions = map[string]string{}
var descriptionsMu sync.Mutex

// Make creates a new [Tag].
//
// The description must be globally unique - if not, this will panic and print
// the file:lineno of the previous registration.
//
// This Tag will merge multiple values (in the event of something like
// errors.Join or MultiError) by simply picking the first value. If you need to
// override this, use MakeWithMerge.
//
// See [Tag.WithDefault] to change the default value.
func Make[T comparable](description string, defaultValue T) Tag[T] {
	return makeImpl(description, &defaultValue, func(values []*T) *T {
		return values[0]
	})
}

// MakeWithMerge creates a new [Tag].
//
// This acts the same as [Make], but also allows you to set a merge function.
func MakeWithMerge[T comparable](description string, defaultValue T, merge MergeFn[T]) Tag[T] {
	return makeImpl(description, &defaultValue, merge)
}

func makeImpl[T comparable](description string, defaultValue *T, merge MergeFn[T]) Tag[T] {
	descriptionsMu.Lock()
	defer descriptionsMu.Unlock()

	if prev, ok := descriptions[description]; ok {
		panic(fmt.Sprintf("errtag.Make(%q) - Duplicate tag - Previously registered at %s", description, prev))
	}
	loc := "<UNKNOWN>:???"
	if _, file, line, ok := runtime.Caller(1); ok {
		loc = fmt.Sprintf("%s:%d", file, line)
	}
	key := &description
	descriptions[description] = loc

	ret := Tag[T]{key, defaultValue, merge}

	knownTagsMu.Lock()
	defer knownTagsMu.Unlock()
	knownTags = append(knownTags, ret)

	return ret
}

// WithDefault returns a variant of this Tag with a different default (for
// [Tag.Apply], etc.).
//
// The returned tag will have the SAME key as `t`. That is, you can probe the
// error with [Tag.Value] with either tag to see the current value. The only
// difference is that if the tag is entirely missing from the error, `t` will
// return the old default and the new tag will return the new default.
//
// This is useful for cases where you want to have distinct Go symbols for
// different well know values of the tag (for example, if the tag has an enum
// type, you may want one tag variant per enum value so that they can be simply
// applied via [Tag.Apply]).
func (t Tag[T]) WithDefault(newDefault T) Tag[T] {
	t.check()
	return Tag[T]{t.key, &newDefault, t.merge}
}
