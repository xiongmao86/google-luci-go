// Copyright 2022 The LUCI Authors.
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

import (
	pb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/gae/service/datastore"
)

type TaskID struct {
	// Target is the task's target backend e.g. "swarming://chromium-swarm".
	Target string `gae:"$target"`
	// ID is the task's id.
	ID string `gae:"$id"`
}

// Task is a representation of a build's task in the datastore.
type Task struct {
	_kind  string `gae:"$kind,Task"`
	TaskId TaskID `gae:"task_id"`
	// Build is the key for the build this entity belongs to.
	Build *datastore.Key `gae:"$parent"`
	// Proto is the pb.Task proto representation of the task.
	Proto *pb.Task `gae:"infra,legacy"`
}
