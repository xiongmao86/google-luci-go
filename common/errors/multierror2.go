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

func NewSequenceBuilder() *SequenceBuilder {
	return &SequenceBuilder{}
}

// SequenceBuilder builds an error sequence out of multiple errors.
type SequenceBuilder struct {
	realErrorCount int     // number of non-nil errors.
	firstRealError *error  // first non-nil error
	vals           []error // all errors.
}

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

func (sb *SequenceBuilder) Extend(errs ...error) *SequenceBuilder {
	sb.extend(errs, false)
	return sb
}

func (sb *SequenceBuilder) MaybeAdd(errs ...error) *SequenceBuilder {
	sb.extend(errs, true)
	return sb
}

func (sb SequenceBuilder) MakeError() error {
	if sb.firstRealError == nil {
		return nil
	}
	return sequence{
		realErrorCount: sb.realErrorCount,
		firstRealError: sb.firstRealError,
		vals:           sb.vals,
	}
}

// sequence is a sequence of multiple errors.
type sequence struct {
	realErrorCount int
	firstRealError *error
	vals           []error
}

// consider setting a recursion limit and panicking if its exceeded.
// Also consider using iteration instead of recursion.
func (s sequence) getRecursiveFirstError() *error {
	ePtr := s.firstRealError
	if ePtr == nil {
		return nil
	}
	err := *ePtr
	switch e := err.(type) {
	case nil:
		return nil
	case sequence:
		return e.getRecursiveFirstError()
	default:
		return ePtr
	}
}

func (s sequence) Error() string {
	switch s.realErrorCount {
	case 0:
		panic("internal error in .../luci/common/errors: sequences with a real error count of zero must never be generated")
	case 1:
		return (*s.firstRealError).Error()
	case 2:
		return fmt.Sprintf("%s (and 1 other error)", *s.firstRealError)
	default:
		return fmt.Sprintf("%s (and %d other errors)", *s.firstRealError, s.realErrorCount-1)
	}
}
