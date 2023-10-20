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

package steps

import (
	"fmt"

	"cloud.google.com/go/cloudbuild/apiv1/v2/cloudbuildpb"
)

func SendUpdatePubsubScript(buildID, project string) *cloudbuildpb.BuildStep {
	pubsubTopic := fmt.Sprintf("projects/%s/topics/update-build", project)
	return &cloudbuildpb.BuildStep{
		Name:       "ubuntu",
		Entrypoint: "/workspace/SendUpdatePubsubScript/send_update_pubsub",
		Env: []string{
			fmt.Sprintf("BUILDBUCKET_ID=%s", buildID),
			fmt.Sprintf("UPDATE_PUBSUB_TOPIC=%s", pubsubTopic),
		},
		WaitFor: []string{"run_bbagent"},
	}
}
