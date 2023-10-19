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
	"strings"

	"cloud.google.com/go/cloudbuild/apiv1/v2/cloudbuildpb"
	bbpb "go.chromium.org/luci/buildbucket/proto"
)

const (
	DownloadAgentStepID = "download_agent"
)

func RunStartBuildTaskScript(buildID, luciProject, secretName, bbHost string) *cloudbuildpb.BuildStep {
	return &cloudbuildpb.BuildStep{
		Name: "gcr.io/cloud-builders/gcloud",
		Id:   "Run_StartBuildTask_Script",
		Args: []string{
			"./workspace/call_start_build_task",
		},
		Env: []string{
			fmt.Sprintf("BUILDBUCKET_ID=%s", buildID),
			fmt.Sprintf("BUILDBUCKET_HOST=%s", bbHost),
			fmt.Sprintf("START_BUILD_TASK_TOKEN_SECRET_NAME=%s", secretName),
			fmt.Sprintf("LUCI_PROJECT=%s", luciProject),
		},
	}
}

func RunCreateBuildbucketAgentContextScript(buildID string) *cloudbuildpb.BuildStep {
	return &cloudbuildpb.BuildStep{
		Name: "gcr.io/cloud-builders/gcloud",
		Id:   "Run_Create_BuildbucketAgentContext_Script",
		Args: []string{
			"./workspace/create_bb_agent_context",
		},
		Env: []string{
			fmt.Sprintf("BUILDBUCKET_ID=%s", buildID),
		},
	}
}

func RunAgent(agentArgs []string) *cloudbuildpb.BuildStep {
	for idx, arg := range agentArgs {
		if strings.Contains(arg, "${BUILDBUCKET_AGENT_CONTEXT_FILE}") {
			agentArgs[idx] = strings.Replace(arg, "${BUILDBUCKET_AGENT_CONTEXT_FILE}", "/workspace/BUILDBUCKET_AGENT_CONTEXT_FILE", 1)
		}
	}
	return &cloudbuildpb.BuildStep{
		Name:    "gcr.io/cloud-builders/gcloud",
		Args:    agentArgs,
		WaitFor: []string{DownloadAgentStepID},
	}
}

func DownloadAgent(agent *bbpb.RunTaskRequest_AgentExecutable) *cloudbuildpb.BuildStep {
	agentUrl := agent.Source["linux-amd64"].Url
	return &cloudbuildpb.BuildStep{
		Name: "gcr.io/cloud-builders/wget",
		Args: []string{
			agentUrl,
		},
		Id: DownloadAgentStepID,
	}
}
