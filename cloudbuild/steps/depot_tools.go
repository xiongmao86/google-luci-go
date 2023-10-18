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
	"cloud.google.com/go/cloudbuild/apiv1/v2/cloudbuildpb"
	"google.golang.org/protobuf/types/known/durationpb"
)

const (
	AddDepotToolsToPath = "add_depot_tools_to_path"
	GitCloneDepotTools  = "git_clone_depot_tools"
)

var DownloadDepotToolsStep = &cloudbuildpb.BuildStep{
	Name: "gcr.io/cloud-builders/git",
	Id:   GitCloneDepotTools,
	Args: []string{
		"clone",
		"https://chromium.googlesource.com/chromium/tools/depot_tools.git",
		"/workspace/depot_tools",
	},
	Timeout: &durationpb.Duration{
		Seconds: 60 * 5,
	},
}
