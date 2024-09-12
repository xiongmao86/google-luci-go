// Copyright 2024 The LUCI Authors.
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

package changepointgrouper

import (
	"context"
	"fmt"
	"time"

	"go.chromium.org/luci/analysis/internal/changepoints"
	"go.chromium.org/luci/analysis/internal/changepoints/groupexporter"
	"go.chromium.org/luci/analysis/internal/tasks/taskspb"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/tq"
	"google.golang.org/protobuf/proto"
)

const (
	groupChangepointsTaskClass = "group-changepoints"
	groupChangepointsQueue     = "group-changepoints"
)

var groupChangepoints = tq.RegisterTaskClass(tq.TaskClass{
	ID:        groupChangepointsTaskClass,
	Prototype: &taskspb.GroupChangepoints{},
	Queue:     groupChangepointsQueue,
	Kind:      tq.NonTransactional,
})

// RegisterTaskHandler registers the handler for update changepoints tasks.
func RegisterTaskHandler(srv *server.Server) error {
	changepointClient, err := changepoints.NewClient(srv.Context, srv.Options.CloudProject)
	if err != nil {
		return errors.Annotate(err, "create changepoint BigQuery client").Err()
	}
	insertClient, err := groupexporter.NewClient(srv.Context, srv.Options.CloudProject)
	if err != nil {
		return errors.Annotate(err, "create insert client").Err()
	}
	srv.RegisterCleanup(func(ctx context.Context) {
		err := changepointClient.Close()
		if err != nil {
			logging.Errorf(ctx, "Cleaning up result ingestion test variant branch BQExporter client: %s", err)
		}
		err = insertClient.Close()
		if err != nil {
			logging.Errorf(ctx, "Cleaning up result ingestion test variant branch BQExporter client: %s", err)
		}
	})
	grouper := &changepointGrouper{
		changepointClient: changepointClient,
		exporter:          *groupexporter.NewExporter(insertClient),
	}
	groupChangepoints.AttachHandler(func(ctx context.Context, payload proto.Message) error {
		task := payload.(*taskspb.GroupChangepoints)
		return grouper.run(ctx, task)
	})
	return nil
}

// Schedule enqueues a task to ingest test verdicts from a build.
func Schedule(ctx context.Context, task *taskspb.GroupChangepoints) error {
	return tq.AddTask(ctx, &tq.Task{
		Title:   fmt.Sprintf("week-%s", task.Week),
		Payload: task,
	})
}

type ChangePointClient interface {
	// ReadChangepoints read changepoints for a certain week. The week is specified by any time at that week in UTC.
	ReadChangepointsRealtime(ctx context.Context, week time.Time) ([]*changepoints.ChangepointRow, error)
}

type changepointGrouper struct {
	changepointClient ChangePointClient
	exporter          groupexporter.Exporter
}

func (c *changepointGrouper) run(ctx context.Context, payload *taskspb.GroupChangepoints) error {
	// Group
	rows, err := c.changepointClient.ReadChangepointsRealtime(ctx, payload.Week.AsTime())
	if err != nil {
		return errors.Annotate(err, "read BigQuery changepoints").Err()
	}
	groups := changepoints.GroupChangepoints(ctx, rows)
	// export
	now := clock.Now(ctx)
	if err := c.exporter.Export(ctx, groups, now); err != nil {
		return errors.Annotate(err, "export").Err()
	}
	return nil
}
