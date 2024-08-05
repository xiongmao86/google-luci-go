// Copyright 2024 The LUCI Authors.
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

// Package validate contains methods for validating inputs.
package validate

import (
	"regexp"
	"regexp/syntax"

	"go.chromium.org/luci/common/errors"
)

var (
	// Unspecified is the error to be used when something is unspecified when it's
	// supposed to.
	Unspecified = errors.Reason("unspecified").Err()

	// DoesNotMatchRe is the error to be used when a string does not match a regex.
	DoesNotMatchRe = errors.Reason("does not match").Err()
)

func UnspecifiedErr() error {
	return Unspecified
}

func DoesNotMatchReErr(r *regexp.Regexp) error {
	return errors.Annotate(DoesNotMatchRe, "should match regex %s", r).Err()
}

// Regexp returns a non-nil error if re is an invalid regular expression.
func Regexp(re string) error {
	// Note: regexp.Compile uses syntax.Perl.
	if _, err := syntax.Parse(re, syntax.Perl); err != nil {
		return err
	}

	return nil
}

// SpecifiedWithRe validates a value is non-empty and matches the given re.
func SpecifiedWithRe(re *regexp.Regexp, value string) error {
	if value == "" {
		return Unspecified
	}
	if !re.MatchString(value) {
		return DoesNotMatchReErr(re)
	}
	return nil
}
