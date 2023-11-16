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

package common

import (
	"fmt"

	"cloud.google.com/go/cloudbuild/apiv1/v2/cloudbuildpb"
	bbpb "go.chromium.org/luci/buildbucket/proto"
)

func generateTaskLink(build *cloudbuildpb.Build, projectID string) string {
	return fmt.Sprintf(
		"https://pantheon.corp.google.com/cloud-build/builds;region=global/%s?project=%s",
		build.Id,
		projectID,
	)
}

func convertStatus(status cloudbuildpb.Build_Status) bbpb.Status {
	finalStatus := bbpb.Status_STATUS_UNSPECIFIED
	switch status {
	case cloudbuildpb.Build_CANCELLED:
		finalStatus = bbpb.Status_CANCELED
	case cloudbuildpb.Build_EXPIRED:
		finalStatus = bbpb.Status_INFRA_FAILURE
	case cloudbuildpb.Build_INTERNAL_ERROR:
		finalStatus = bbpb.Status_INFRA_FAILURE
	case cloudbuildpb.Build_PENDING:
		finalStatus = bbpb.Status_SCHEDULED
	case cloudbuildpb.Build_FAILURE:
		finalStatus = bbpb.Status_FAILURE
	case cloudbuildpb.Build_QUEUED:
		finalStatus = bbpb.Status_SCHEDULED
	case cloudbuildpb.Build_SUCCESS:
		finalStatus = bbpb.Status_SUCCESS
	case cloudbuildpb.Build_WORKING:
		finalStatus = bbpb.Status_STARTED
	case cloudbuildpb.Build_TIMEOUT:
		finalStatus = bbpb.Status_INFRA_FAILURE
	}
	return finalStatus
}

func ConvertCloudBuildToBuildbucketTask(build *cloudbuildpb.Build, updateID int64, projectID string) *bbpb.Task {
	return &bbpb.Task{
		Id: &bbpb.TaskID{
			Id:     build.Id,
			Target: fmt.Sprintf("cloudbuild://%s", projectID),
		},
		Link:     generateTaskLink(build, projectID),
		UpdateId: updateID,
		Status:   convertStatus(build.Status),
	}
}
