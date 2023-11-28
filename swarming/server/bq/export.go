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
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/tq"
	"go.chromium.org/luci/swarming/server/bq/tasksbq"
)

func RegisterTQTasks() {
	tq.RegisterTaskClass(tq.TaskClass{
		ID:        "bq-export-interval",
		Kind:      tq.NonTransactional,
		Prototype: &tasksbqpb.CreateExportTask{},
		Queue:     "bq-export-interval",
		Handler: func(ctx context.Context, payload proto.Message) error {
			return exportTask(ctx, payload.(*tasksbqpb.CreateExportTask))
		},
	})
}

const minAge = 2 * time.Minute
const maxTasksToSchedule = 20

// ScheduleExportTasks creates a series of tasks responsible for
// exporting a specific time interval to bigquery. All of the TQ tasks scheduled
// will cover the range [NextExport, cutoff). If exports fall behind schedule,
// the scheduler will try and catch up as much as possible by spawning as many
// tasks as possible. A `DuplicationKey` is used to ensure that no duplicate
// tasks are created if there are temporary failures to write to datastore. Will
// schedule a maxium of MaxTasksToSchedule export tasks.
func ScheduleExportTasks(ctx context.Context, t ExportType, datasetID string) error {
	cutoff := clock.Now(ctx).Add(-minAge).Truncate(time.Minute)
	logging.Infof(ctx, "Scheduling export tasks: %s - %s", datasetID, cutoff.String())
	sch := ExportSchedule{Key: t.exportScheduleKey(ctx)}
	err := datastore.Get(ctx, &sch)
	if err != nil {
		if errors.Is(err, datastore.ErrNoSuchEntity) {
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
		if sch.NextExport.Add(exportDuration).After(cutoff) || i >= maxTasksToSchedule {
			logging.Infof(ctx, "Scheduling export tasks done: %s", sch.NextExport.String())
			break
		}
		payload := tasksbqpb.CreateExportTask{
			DatasetId: datasetID,
			Start:     timestamppb.New(sch.NextExport),
			Duration:  durationpb.New(exportDuration),
		}
		dedupKey := fmt.Sprintf("%s:%d:%d", datasetID, sch.NextExport.Unix(), exportDuration)
		task := tq.Task{
			DeduplicationKey: dedupKey,
			Payload:          &payload,
		}
		logging.Debugf(ctx, "Triggering export task: %s - %+v", dedupKey, &payload)
		err = tq.AddTask(ctx, &task)
		if err != nil {
			return err
		}
		sch.NextExport = sch.NextExport.Add(exportDuration)
		logging.Debugf(ctx, "Updating global export state: %+v", sch)
		if err != nil {
			return err
		}
		i += 1
	}
	err = datastore.Put(ctx, &sch)
	return nil
}

func exportTask(ctx context.Context, et *tasksbqpb.CreateExportTask) error {
	logging.Infof(ctx, "ExportTask started for %s - %s - %d", et.DatasetId, et.Start.AsTime().String(), et.Duration)
	return nil
}
