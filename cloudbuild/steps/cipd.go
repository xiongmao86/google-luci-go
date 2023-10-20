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

// Please excuse this hardcoding. Just for demo purposes.
const (
	CallStartBuildTaskScriptCIPDPath            = "experimental/randymaldonado_at_google.com/tools/luci/cloudbuildbackend/call_start_build_task/linux-amd64"
	CreateBuildbucketAgentContextScriptCIPDPath = "experimental/randymaldonado_at_google.com/tools/luci/cloudbuildbackend/create_bb_agent_context/linux-amd64"
	SendUpdatePubsubScriptCIPDPath              = "experimental/randymaldonado_at_google.com/tools/luci/cloudbuildbackend/send_pubsub_update/linux-amd64"
)

func CreateCIPDSteps() []*cloudbuildpb.BuildStep {
	steps := []*cloudbuildpb.BuildStep{}

	steps = append(steps, CreateEnsureFile("CallStartBuildTaskScript", CallStartBuildTaskScriptCIPDPath, "latest"))
	steps = append(steps, EnsureCIPDPackage("CallStartBuildTaskScript", CallStartBuildTaskScriptCIPDPath))

	steps = append(steps, CreateEnsureFile("CreateBuildbucketAgentContextScript", CreateBuildbucketAgentContextScriptCIPDPath, "latest"))
	steps = append(steps, EnsureCIPDPackage("CreateBuildbucketAgentContextScript", CreateBuildbucketAgentContextScriptCIPDPath))

	steps = append(steps, CreateEnsureFile("SendUpdatePubsubScript", SendUpdatePubsubScriptCIPDPath, "latest"))
	steps = append(steps, EnsureCIPDPackage("SendUpdatePubsubScript", SendUpdatePubsubScriptCIPDPath))
	return steps
}

func CreateEnsureFile(name, cipdPath, version string) *cloudbuildpb.BuildStep {
	return &cloudbuildpb.BuildStep{
		Name:       "gcr.io/cloud-builders/gcloud",
		Entrypoint: bash,
		Id:         fmt.Sprintf("%s_create_ensure_file", name),
		Args: []string{
			"-c",
			fmt.Sprintf("echo '%s %s' > /workspace/%s.txt", cipdPath, version, name),
		},
	}
}

func EnsureCIPDPackage(name, cipdPath string) *cloudbuildpb.BuildStep {
	return &cloudbuildpb.BuildStep{
		Name:       "gcr.io/cloud-builders/gcloud",
		Id:         fmt.Sprintf("cipd_ensure_%s", name),
		Entrypoint: bash,
		Args: []string{
			"/workspace/depot_tools/cipd",
			"ensure",
			"-ensure-file",
			fmt.Sprintf("/workspace/%s.txt", name),
			"-root",
			fmt.Sprintf("/workspace/%s/", name),
		},
		WaitFor: []string{fmt.Sprintf("%s_create_ensure_file", name)},
	}
}

var PrintCPU = &cloudbuildpb.BuildStep{
	Name: "ubuntu",
	Args: []string{"lscpu"},
}
