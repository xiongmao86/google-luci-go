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
		Name:       "ubuntu",
		Entrypoint: "/workspace/CallStartBuildTaskScript/call_start_build_task",
		Id:         "Run_StartBuildTask_Script",
		Env: []string{
			fmt.Sprintf("BUILDBUCKET_ID=%s", buildID),
			fmt.Sprintf("BUILDBUCKET_HOST=%s", bbHost),
			fmt.Sprintf("START_BUILD_TASK_TOKEN_SECRET_NAME=%s", secretName),
			fmt.Sprintf("LUCI_PROJECT=%s", luciProject),
		},
		WaitFor: []string{
			DownloadAgentStepID,
			"cipd_ensure_SendUpdatePubsubScript",
			"cipd_ensure_CallStartBuildTaskScript",
			"cipd_ensure_CreateBuildbucketAgentContextScript",
		},
	}
}

func RunCreateBuildbucketAgentContextScript(buildID string) *cloudbuildpb.BuildStep {
	return &cloudbuildpb.BuildStep{
		Name:       "ubuntu",
		Entrypoint: "/workspace/CreateBuildbucketAgentContextScript/create_bb_agent_context",
		Id:         "Run_Create_BuildbucketAgentContext_Script",
		Env: []string{
			fmt.Sprintf("BUILDBUCKET_ID=%s", buildID),
		},
		WaitFor: []string{"Run_StartBuildTask_Script"},
	}
}

func RunAgent(agentArgs []string) *cloudbuildpb.BuildStep {
	entrypoint := fmt.Sprintf("/workplace/%s", agentArgs[0])
	for idx, arg := range agentArgs {
		if strings.Contains(arg, "${BUILDBUCKET_AGENT_CONTEXT_FILE}") {
			agentArgs[idx] = strings.Replace(arg, "${BUILDBUCKET_AGENT_CONTEXT_FILE}", "/workspace/BuildbucketAgentContext.json", 1)
		}
	}
	return &cloudbuildpb.BuildStep{
		Name:       "ubuntu",
		Id:         "run_bbagent",
		Entrypoint: entrypoint,
		Args:       agentArgs[1:],
		WaitFor:    []string{DownloadAgentStepID, "Run_Create_BuildbucketAgentContext_Script"},
	}
}

func DownloadAgent(agent *bbpb.RunTaskRequest_AgentExecutable) *cloudbuildpb.BuildStep {
	agentUrl := agent.Source["linux-amd64"].Url
	return &cloudbuildpb.BuildStep{
		Name: "gcr.io/cloud-builders/wget",
		Args: []string{
			"-O",
			"/workspace/bbagent",
			agentUrl,
		},
		Id: DownloadAgentStepID,
	}
}
