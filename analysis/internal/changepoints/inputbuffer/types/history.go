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

// Package types defines the structs used in the input buffer.
// We could define the structs in the input buffer itself, but it may lead to
// circular dependencies, for example:
// inputbuffer <-> bayesian
package types

import "time"

type History struct {
	// Verdicts, sorted by commit position (oldest first), and
	// then result time (oldest first).
	Verdicts []PositionVerdict
}

type PositionVerdict struct {
	// The commit position for the verdict.
	CommitPosition int
	// Denotes whether this verdict is a simple expected verdict or not.
	// A simple expected verdict has only one test result, which is expected.
	IsSimpleExpected bool
	// The time that this verdict is produced.
	// When stored, it is truncated to the nearest hour.
	Hour time.Time
	// The details of the verdict.
	Details VerdictDetails
}

type VerdictDetails struct {
	// Whether a verdict is exonerated or not.
	IsExonerated bool
	// Details of the runs in the verdict.
	Runs []Run
}

type Run struct {
	// Number of non-skipped expected results in the run.
	ExpectedResultCount int
	// Number of non-skipped unexpected results in the run.
	UnexpectedResultCount int
	// Whether this run is a duplicate run.
	IsDuplicate bool
}
