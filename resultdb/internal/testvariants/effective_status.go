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

package testvariants

import (
	"fmt"

	pb "go.chromium.org/luci/resultdb/proto/v1"
)

// Represents the values of a virtual field used for sorting results by "effective"
// test verdict status V2 (that is, verdict status after override statuses like exoneration
// are applied).
type StatusV2Effective int

const (
	// Defines the possible values of StatusV2Effective and their sort order.
	StatusV2EffectiveFailed           StatusV2Effective = 1
	StatusV2EffectiveExecutionErrored StatusV2Effective = 2
	StatusV2EffectivePrecluded        StatusV2Effective = 3
	StatusV2EffectiveFlaky            StatusV2Effective = 4
	StatusV2EffectiveExonerated       StatusV2Effective = 5

	// For performance reasons, passed and skipped results have equivalent sort priority.
	StatusV2EffectivePassedOrSkipped StatusV2Effective = 6
)

func (s StatusV2Effective) String() string {
	switch s {
	case StatusV2EffectiveExonerated:
		return "EXONERATED"
	case StatusV2EffectivePassedOrSkipped:
		return "PASSED_OR_SKIPPED"
	case StatusV2EffectiveFailed:
		return "FAILED"
	case StatusV2EffectiveExecutionErrored:
		return "EXECUTION_ERRORED"
	case StatusV2EffectivePrecluded:
		return "PRECLUDED"
	case StatusV2EffectiveFlaky:
		return "FLAKY"
	default:
		panic("unknown StatusV2Effective")
	}
}

func ParseStatusV2Effective(s string) (StatusV2Effective, error) {
	switch s {
	case "EXONERATED":
		return StatusV2EffectiveExonerated, nil
	case "PASSED_OR_SKIPPED":
		return StatusV2EffectivePassedOrSkipped, nil
	case "FAILED":
		return StatusV2EffectiveFailed, nil
	case "EXECUTION_ERRORED":
		return StatusV2EffectiveExecutionErrored, nil
	case "PRECLUDED":
		return StatusV2EffectivePrecluded, nil
	case "FLAKY":
		return StatusV2EffectiveFlaky, nil
	default:
		return 0, fmt.Errorf("unknown StatusV2Effective: %s", s)
	}
}

func CalculateEffectiveStatusV2(s pb.TestVerdict_Status, os pb.TestVerdict_StatusOverride) StatusV2Effective {
	// This should be kept in sync with the SQL in query.go.
	switch {
	case os == pb.TestVerdict_EXONERATED:
		return StatusV2EffectiveExonerated
	case s == pb.TestVerdict_PASSED || s == pb.TestVerdict_SKIPPED:
		return StatusV2EffectivePassedOrSkipped
	case s == pb.TestVerdict_FAILED:
		return StatusV2EffectiveFailed
	case s == pb.TestVerdict_EXECUTION_ERRORED:
		return StatusV2EffectiveExecutionErrored
	case s == pb.TestVerdict_PRECLUDED:
		return StatusV2EffectivePrecluded
	case s == pb.TestVerdict_FLAKY:
		return StatusV2EffectiveFlaky
	default:
		panic(fmt.Sprintf("unknown test verdict status: %v", s))
	}
}
