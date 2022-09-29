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

package metrics

import (
	"context"

	"go.chromium.org/luci/buildbucket/appengine/model"
	pb "go.chromium.org/luci/buildbucket/proto"
)

// TaskCompleted updates metrics for a task completion event.
func TaskCompleted(ctx context.Context, b *model.Build) {
	task, bldrpb := b.Proto.Infra.Backend.Task, b.Proto.Builder
	cycleD := task.EndTime.AsTime().Sub(b.CreateTime).Seconds()
	var runD float64

	if task.StartTime != nil {
		runD = task.EndTime.AsTime().Sub(task.StartTime.AsTime()).Seconds()
	}

	ctx = WithBuilder(ctx, bldrpb.Project, bldrpb.Bucket, bldrpb.Builder)
	exps := b.ExperimentsString()
	status := pb.Status_name[int32(task.Status)]
	V2.TaskCountCompleted.Add(ctx, 1, status, exps)
	V2.TaskDurationCycle.Add(ctx, cycleD, status, exps)
	if task.StartTime != nil {
		V2.TaskDurationRun.Add(ctx, runD, status, exps)
	}
}

// TaskStarted updates metrics for a task start event.
func TaskStarted(ctx context.Context, b *model.Build) {
	task := b.Proto.Infra.Backend.Task
	bldrpb := b.Proto.Builder
	// task, bldrpb := b.Proto.Infra.Backend.Task, b.Proto.Builder
	var schD float64

	// v2
	ctx = WithBuilder(ctx, bldrpb.Project, bldrpb.Bucket, bldrpb.Builder)
	exps := b.ExperimentsString()
	V2.TaskCountStarted.Add(ctx, 1, exps)
	if task.StartTime != nil {
		schD = task.StartTime.AsTime().Sub(b.CreateTime).Seconds()
		V2.TaskDurationScheduling.Add(ctx, schD, exps)
	}
}
