// Copyright 2020 The LUCI Authors.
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

package run

import (
	"go.chromium.org/luci/common/errors"
	apipb "go.chromium.org/luci/cv/api/v1"
)

var (
	finalStatuses = []Status{Status_SUCCEEDED, Status_CANCELLED, Status_FAILED}
	runStatusMap  = map[Status]apipb.Run_Status{
		Status_STATUS_UNSPECIFIED:     apipb.Run_STATUS_UNSPECIFIED,
		Status_PENDING:                apipb.Run_PENDING,
		Status_RUNNING:                apipb.Run_RUNNING,
		Status_WAITING_FOR_SUBMISSION: apipb.Run_WAITING_FOR_SUBMISSION,
		Status_SUBMITTING:             apipb.Run_SUBMITTING,
		Status_ENDED_MASK:             apipb.Run_ENDED_MASK,
		Status_SUCCEEDED:              apipb.Run_SUCCEEDED,
		Status_FAILED:                 apipb.Run_FAILED,
		Status_CANCELLED:              apipb.Run_CANCELLED,
	}
)

// IsEnded returns true if the given status is final.
func IsEnded(status Status) bool {
	return status&Status_ENDED_MASK == Status_ENDED_MASK
}

// ToAPIRunStatus returns the corresponding API Run status enum for a given
// internal Run status.
//
// panic if there is no corresponding status
func ToAPIRunStatus(status Status) apipb.Run_Status {
	ret, ok := runStatusMap[status]
	if !ok {
		panic(errors.Reason("ToAPIRunStatus: no corresponding API Run status for %s", status))
	}
	return ret
}
