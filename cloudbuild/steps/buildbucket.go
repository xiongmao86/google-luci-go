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
	DownloadAgentStepID      = "download_agent"
	PrepareAgentScriptStepID = "prepare_agent_script"
	RunBbagentStepID         = "run_bbagent"
)

func DownloadAgent(agent *bbpb.RunTaskRequest_AgentExecutable) *cloudbuildpb.BuildStep {
	agentUrl := fmt.Sprintf("https://%s", agent.GetSource()["infra/tools/luci/bbagent/linux-amd64"].GetUrl())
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

func RunCallPrepareAgentScript(secrets *bbpb.BuildSecrets) *cloudbuildpb.BuildStep {
	return &cloudbuildpb.BuildStep{
		Name:       "ubuntu",
		Entrypoint: "/workspace/PrepareAgent/PrepareAgent",
		Id:         PrepareAgentScriptStepID,
		Env: []string{
			fmt.Sprintf("START_BUILD_TOKEN=%s", secrets.GetStartBuildToken()),
			fmt.Sprintf("RESULTDB_INVOCATION_UPDATE_TOKEN=%s", secrets.GetResultdbInvocationUpdateToken()),
		},
	}
}

func RunAgent(agentArgs []string) *cloudbuildpb.BuildStep {
	for idx, arg := range agentArgs {
		if strings.Contains(arg, "${BUILDBUCKET_AGENT_CONTEXT_FILE}") {
			agentArgs[idx] = strings.Replace(arg, "${BUILDBUCKET_AGENT_CONTEXT_FILE}", "/workspace/BuildbucketAgentContext.json", 1)
		}
	}
	return &cloudbuildpb.BuildStep{
		Name:       "busybox",
		Id:         RunBbagentStepID,
		Entrypoint: "/workspace/bbagent",
		Args:       agentArgs,
		WaitFor:    []string{DownloadAgentStepID, PrepareAgentScriptStepID},
	}
}
