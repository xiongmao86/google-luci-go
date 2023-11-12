// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package typed is a strictly typed wrapper around cmp.Diff.
package typed

import (
	"fmt"
	"regexp"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"
)

// Diff is just like cmp.Diff but it forces got and want to have the same type
// and includes protocmp.Transform().
//
// This will result in more informative compile-time errors.
// protocmp.Transform() is necessary for any protocol buffer comparison, and it
// correctly does nothing if the arguments that we pass in are hereditarily
// non-protobufs. So, for developer convenience, let's just always add it.
func Diff[T any](got T, want T, opts ...cmp.Option) string {
	opts = append(opts, protocmp.Transform())
	return cmp.Diff(got, want, opts...)
}

var matchesNonempty = regexp.MustCompile(".")

// MatchesNonempty matches nonempty strings.
func MatchesNonempty() *regexp.Regexp {
	return matchesNonempty
}

// ErrorToString takes an error and converts it to its message by calling .Error().
//
// ErrorToString will return "" if and only if e is nil.
// In order to achieve this invariant, ErrorToString will panic if it is given
// a non-nil error that stringifies to the empty string.
func ErrorToString(e error) string {
	if e == nil {
		return ""
	}
	if msg := e.Error(); msg == "" {
		panic(`You have a non-nil error that stringifies to "". I bet you $1 your code has a bug in it.`)
	} else {
		return msg
	}
}

// ErrorMatches checks if an error matches a regular expression.
//
// This function panics if e is a non-nil error that stringifies to the empty string.
func ErrorMatches(e error, r *regexp.Regexp) error {
	s := ErrorToString(e)
	switch {
	case r == nil && s == "":
		return nil
	case r == nil && s != "":
		return fmt.Errorf("unexpected non-empty message: %s", s)
	}
	stringIsEmpty := s == ""
	stringMatches := r.MatchString(s)
	switch {
	case stringIsEmpty && stringMatches:
		return fmt.Errorf("nil error does not match non-nil pattern regexp.MustCompile(%q)", r.String())
	case stringIsEmpty && !stringMatches:
		return fmt.Errorf("nil error does not match regexp.MustCompile(%q)", r.String())
	case !stringIsEmpty && stringMatches:
		return nil
	case !stringIsEmpty && !stringMatches:
		return fmt.Errorf("bad non-nil error: %s", s)
	}
	panic("internal error in testing/typed/diff.go: control reached end of ErrorMatches")
}
