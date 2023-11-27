// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package bq

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/tq"
	"go.chromium.org/luci/swarming/proto/tasks"
)

func RegisterTQTasks() {
	tq.RegisterTaskClass(tq.TaskClass{
		ID:        "bq-export-interval",
		Kind:      tq.NonTransactional,
		Prototype: &taskspb.CreateExportTask{},
		Queue:     "bq-export-interval",
		Handler: func(ctx context.Context, payload proto.Message) error {
			return exportTask(ctx, payload.(*taskspb.CreateExportTask))
		},
	})
}

const MinAge = 2 * time.Minute
const MaxTasksToSchedule = 20

// ScheduleExportTasks schedules bq export of swarming datatore entities to 4 bigquery analytics tables.
// TODO only works on a test table for now..
func ScheduleExportTasks(ctx context.Context) error {
	return scheduleExportTasksForTable(ctx, "test-table")
}

// scheduleExportTasksForTable creates a series of tasks responsible for exporting a specific time interval to bigquery.
// All of the TQ tasks scheduled will cover the range [NextExport, cutoff).
// If exports fall behind schedule, the scheduler will try and catch up as much as possible by spawning as many tasks as possible.
// A `DuplicationKey` is used to ensure that no duplicate tasks are created if there are temporary failures to write to datastore.
// Will schedule a maxium of MaxTasksToSchedule export tasks.
func scheduleExportTasksForTable(ctx context.Context, tableName string) error {
	cutoff := clock.Now(ctx).Add(-MinAge).Truncate(time.Minute)
	logging.Infof(ctx, "Scheduling export tasks: %s - %s", tableName, cutoff.String())
	sch := ExportSchedule{Key: exportScheduleKey(ctx, tableName)}
	err := datastore.Get(ctx, &sch)
	if err != nil {
		if datastore.IsErrNoSuchEntity(err) {
			sch.NextExport = cutoff
			return datastore.Put(ctx, &sch)
		} else {
			return err
		}
	}
	i := 0
	for {
		// At this point, we have generated exports up until the cutoff point
		// Or we have reached maximum number of export tasks to schedule.
		if sch.NextExport.Add(ExportDuration).After(cutoff) || i >= MaxTasksToSchedule {
			logging.Infof(ctx, "Scheduling export tasks done: %s", sch.NextExport.String())
			break
		}
		payload := taskspb.CreateExportTask{
			TableName: tableName,
			Start:     timestamppb.New(sch.NextExport),
			Duration:  durationpb.New(ExportDuration),
		}
		dedupKey := fmt.Sprintf("%s:%d:%d", tableName, sch.NextExport.Unix(), ExportDuration)
		task := tq.Task{
			DeduplicationKey: dedupKey,
			Payload:          &payload,
		}
		logging.Debugf(ctx, "Triggering export task: %s - %+v", dedupKey, &payload)
		err = tq.AddTask(ctx, &task)
		if err != nil {
			return err
		}
		sch.NextExport = sch.NextExport.Add(ExportDuration)
		logging.Debugf(ctx, "Updating global export state: %+v", sch)
		err = datastore.Put(ctx, &sch)
		if err != nil {
			return err
		}
		i += 1

	}
	return nil
}

func exportTask(ctx context.Context, et *taskspb.CreateExportTask) error {
	logging.Infof(ctx, "ExportTask started for %s - %s - %d", et.TableName, et.Start.AsTime().String(), et.Duration)
	return nil
}
