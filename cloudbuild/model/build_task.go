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

package model

// BuildTask stores the relationship between buildbucket build and cloud build.
type BuildTask struct {
	_kind string `gae:"$kind,BuildTask"`

	ID string `gae:"$id"`
	// Stores the requestId sent via RunTaskRequest to ensure the RPC is idempotent.
	RunTaskRequestID string `gae:"run_task_request_id,noindex"`
	// The ID for the buildbucket build
	BuildbucketBuildID string `gae:"buildbucket_build_id"`
	// The ID for the Cloud Build
	CloudBuildID string `gae:"cloud_build_id"`
	// The Name for the Cloud Build
	CloudBuildName string `gae:"cloud_build_name"`
	// The last updateId that was sent to buildbucket
	LastUpdateID int64 `gae:"last_update_id,noindex"`
}
