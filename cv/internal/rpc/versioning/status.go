// Copyright 2021 The LUCI Authors.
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

package versioning

import (
	"fmt"

	apiv0pb "go.chromium.org/luci/cv/api/v0"
	apiv1pb "go.chromium.org/luci/cv/api/v1"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"
)

var (
	// TryjobStatusV0 maps the status code between internal tryjob and V0 tryjob.
	// and V0 tryjob status.
	TryjobStatusV0 = map[tryjob.Status]apiv0pb.Tryjob_Status{
		tryjob.Status_STATUS_UNSPECIFIED: apiv0pb.Tryjob_STATUS_UNSPECIFIED,
		tryjob.Status_PENDING:            apiv0pb.Tryjob_PENDING,
		tryjob.Status_TRIGGERED:          apiv0pb.Tryjob_TRIGGERED,
		tryjob.Status_ENDED:              apiv0pb.Tryjob_ENDED,
		tryjob.Status_CANCELLED:          apiv0pb.Tryjob_CANCELLED,
		tryjob.Status_UNTRIGGERED:        apiv0pb.Tryjob_UNTRIGGERED,
	}

	// TryjobResultStatusV0 maps the status code between internal tryjob result
	// and V0 tryjob result.
	TryjobResultStatusV0 = map[tryjob.Result_Status]apiv0pb.Tryjob_Result_Status{
		tryjob.Result_RESULT_STATUS_UNSPECIFIED: apiv0pb.Tryjob_Result_RESULT_STATUS_UNSPECIFIED,
		tryjob.Result_UNKNOWN:                   apiv0pb.Tryjob_Result_UNKNOWN,
		tryjob.Result_SUCCEEDED:                 apiv0pb.Tryjob_Result_SUCCEEDED,
		tryjob.Result_FAILED_PERMANENTLY:        apiv0pb.Tryjob_Result_FAILED_PERMANENTLY,
		tryjob.Result_FAILED_TRANSIENTLY:        apiv0pb.Tryjob_Result_FAILED_TRANSIENTLY,
	}
)

func init() {
	// Verify that the maps contain entries for the entire set of the internal
	// enmumerations.
	//
	// If an internal status is not applicable in a given API version,
	// add the status with STATUS_UNSPECIFIED. Non-applicable statuses
	// should be handled explicitly in the API handler w/o using these maps.
	for _, val := range tryjob.Status_value {
		if _, ok := TryjobStatusV0[tryjob.Status(val)]; !ok {
			panic(fmt.Sprintf("TryjobStatusV0 is outdated; missing %q", tryjob.Status_name[val]))
		}
	}
	for _, val := range tryjob.Result_Status_value {
		if _, ok := TryjobResultStatusV0[tryjob.Result_Status(val)]; !ok {
			panic(fmt.Sprintf("TryjobResultStatusV0 is outdated; missing %q", tryjob.Result_Status_name[val]))
		}
	}
}

// RunStatusV0 converts internal CV status to public V0 status.
func RunStatusV0(s run.Status) apiv0pb.Run_Status {
	return apiv0pb.Run_Status(s)
}

// RunStatusV1 converts internal CV status to public V1 status.
func RunStatusV1(s run.Status) apiv1pb.Run_Status {
	return apiv1pb.Run_Status(s)
}
