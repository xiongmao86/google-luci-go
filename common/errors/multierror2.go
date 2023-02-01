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
	realErrorCount int
	vals           []error
}

func (sb *SequenceBuilder) Extend(errs ...error) *SequenceBuilder {
	for _, err := range errs {
		if err != nil {
			sb.realErrorCount++
		}
		sb.vals = append(sb.vals, err)
	}
	return sb
}

func (sb *SequenceBuilder) MaybeAdd(errs ...error) *SequenceBuilder {
	for _, err := range errs {
		if err != nil {
			sb.realErrorCount++
			sb.vals = append(sb.vals, err)
		}
	}
	return sb
}

func (sb SequenceBuilder) MakeError() error {
	if sb.realErrorCount == 0 {
		return nil
	}
	return sequence{vals: sb.vals}
}

// sequence is a sequence of multiple errors.
type sequence struct {
	vals []error
}

func (s sequence) Error() string {
	n, err := s.summary()
	switch n {
	case 0:
		// Should this be "" instead?
		return "(0 errors)"
	case 1:
		return err.Error()
	case 2:
		return fmt.Sprintf("%s (and 1 other error)", err)
	default:
		return fmt.Sprintf("%s (and %d other errors)", err, n-1)
	}
}

func (s sequence) summary() (n int, first error) {
	for _, e := range s.vals {
		if e != nil {
			if n == 0 {
				first = e
			}
			n++
		}
	}
	return
}
