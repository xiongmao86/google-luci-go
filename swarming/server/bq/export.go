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

func registerTQTasks() {
	tq.RegisterTaskClass(tq.TaskClass{
		ID:        "bq-export-task",
		Kind:      tq.NonTransactional,
		Prototype: &taskspb.CreateExportTask{},
		Queue:     "bq-export-task",
		Handler: func(ctx context.Context, payload proto.Message) error {
			return exportTask(ctx, payload.(*taskspb.CreateExportTask))
		},
	})
}

const MinAge = 2 * time.Minute

// scheduleExportTasks creates a series of tasks. Each of the tasks is responsible for exporting a range of values from a datastore table to bigquery.
// The scheduled export tasks will cover the range [NextExport, cutoff).
// If exports fall behind schedule, the scheduler will try and catch up as much as possible.
// A `DuplicationKey` is used to ensure that no duplicate tasks are created if there are temporary failures to write to datastore.
// Exporter will panic if the time between cutoff and NextExport are not divisible by ExportDuration.
func scheduleExportTasks(ctx context.Context, tableName string) error {
	cutoff := clock.Now(ctx).Add(-MinAge).Truncate(time.Minute)
	logging.Infof(ctx, "Scheduling export tasks: %s - %s", tableName, cutoff.String())
	sch := ExportSchedule{Key: exportScheduleKey(ctx, tableName)}
	err := datastore.Get(ctx, &sch)
	if err != nil {
		if datastore.IsErrNoSuchEntity(err) {
			sch.NextExport = cutoff
			// TODO(jonahhooper) check whether the logs for just returning err will be good enough
			return datastore.Put(ctx, &sch)
		} else {
			return err
		}
	}
	// TODO check that ExportDuration always divides cutoff - lastWrite
	for {
		// At this point, we have generated exports up until the cutoff point
		if sch.NextExport.Add(ExportDuration).After(cutoff) {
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

	}
	return nil
}

func exportTask(ctx context.Context, et *taskspb.CreateExportTask) error {
	return nil
}
