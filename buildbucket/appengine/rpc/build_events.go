// Copyright 2020 The LUCI Authors.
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

package rpc

import (
	"context"

	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/sync/parallel"
	"go.chromium.org/luci/server/auth"

	"go.chromium.org/luci/buildbucket/appengine/internal/metrics"
	"go.chromium.org/luci/buildbucket/appengine/model"
	"go.chromium.org/luci/buildbucket/appengine/tasks"
	taskdefs "go.chromium.org/luci/buildbucket/appengine/tasks/defs"
)

func buildCreated(ctx context.Context, b *model.Build) {
	metrics.BuildCreated(ctx, b)
}

func buildStarted(ctx context.Context, b *model.Build) {
	logging.Infof(ctx, "Build %d: started", b.ID)
	metrics.BuildStarted(ctx, b)
}

func buildStarting(ctx context.Context, b *model.Build) error {
	return notifyPubSub(ctx, b)
}

func buildCompleted(ctx context.Context, b *model.Build) {
	logging.Infof(ctx, "Build %d: completed by %q with status %q", b.ID, auth.CurrentIdentity(ctx), b.Status)
	metrics.BuildCompleted(ctx, b)
}

func buildCompleting(ctx context.Context, b *model.Build) error {
	bqTask := &taskdefs.ExportBigQuery{BuildId: b.ID}
	invTask := &taskdefs.FinalizeResultDB{BuildId: b.ID}
	return parallel.FanOutIn(func(tks chan<- func() error) {
		tks <- func() error { return notifyPubSub(ctx, b) }
		tks <- func() error { return tasks.ExportBigQuery(ctx, bqTask) }
		tks <- func() error { return tasks.FinalizeResultDB(ctx, invTask) }
	})
}
