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

package errors

import "fmt"

// NewSequenceBuilder produces a new sequence.
func NewSequenceBuilder() *SequenceBuilder {
	return &SequenceBuilder{}
}

// SequenceBuilder builds an error sequence out of multiple errors.
type SequenceBuilder struct {
	realErrorCount int     // number of non-nil errors
	firstRealError *error  // first non-nil error
	vals           []error // all errors
}

// extend adds new elements to a sequence of errors. skipNil controls whether
// new nil errors that we encounter are skipped or added.
func (sb *SequenceBuilder) extend(errs []error, skipNil bool) {
	for _, err := range errs {
		switch err {
		case nil:
			if !skipNil {
				sb.vals = append(sb.vals, err)
			}
		default:
			sb.realErrorCount++
			sb.vals = append(sb.vals, err)
			if sb.firstRealError == nil {
				sb.firstRealError = &sb.vals[len(sb.vals)-1]
			}
		}
	}
}

// Extend adds new errors to our error sequence, regardless of whether they are nil or not.
func (sb *SequenceBuilder) Extend(errs ...error) *SequenceBuilder {
	sb.extend(errs, false)
	return sb
}

// MaybeAdd adds new errors to our error sequence. Each individual error is added if and only if
// the error is non-nil.
func (sb *SequenceBuilder) MaybeAdd(errs ...error) *SequenceBuilder {
	sb.extend(errs, true)
	return sb
}

// MakeError produces an error from our sequence.
//
// This method is intentionally not called "Error" to avoid a collision with the error interface.
func (sb SequenceBuilder) MakeError() error {
	if sb.firstRealError == nil {
		return nil
	}
	return sequence(sb)
}

// sequence is a sequence of multiple errors.
type sequence struct {
	realErrorCount int     // number of non-nil errors
	firstRealError *error  // first non-nil error
	vals           []error // sequence of vals
}

// innerError is a helper function to support the production of reasonable error messages
// from nested error sequences.
//
// This function can infinite loop if given nested
func innerError(e error) string {
	cur := e
	depth := 0
	for {
		switch et := cur.(type) {
		case nil:
			return ""
		case sequence:
			ePtr := et.firstRealError
			if ePtr == nil {
				return ""
			}
			cur = *ePtr
		default:
			switch {
			case depth <= 0:
				return e.Error()
			default:
				return fmt.Sprintf("nested error containing %q", e)
			}
		}
		depth++
	}
}

// Error serializes a sequence.
//
// We enforce the convention that a sequence consisting only of nil values (or an empty sequence,
// where it vacuously holds that all elements are nil) is malformed. It should not be possible to
// produce such a sequence using the public API of this module.
func (s sequence) Error() string {
	switch s.realErrorCount {
	case 0:
		panic("internal error in .../luci/common/errors: sequences with a real error count of zero must never be generated")
	case 1:
		return innerError(*s.firstRealError)
	case 2:
		return fmt.Sprintf("%s (and 1 other error)", innerError(*s.firstRealError))
	default:
		return fmt.Sprintf("%s (and %d other errors)", innerError(*s.firstRealError), s.realErrorCount-1)
	}
}
