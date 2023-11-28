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
	"time"

	"go.chromium.org/luci/gae/service/datastore"
)

type ExportType string

const (
	// NonExistentTestTable is only to be used for testing.
	NonExistentTestTable ExportType = "test_table"
	// TaskRequests exports to the `task_requests` bigquery table in all
	// swarming datasets.
	TaskRequests ExportType = "task_requests"
)

func (t ExportType) ResolveTable() string {
	return string(t)
}

// ExportSchedule stores the highest timestamp which has been exported to
// bigquery for a specific type of data.
// Tasks which are higher than NextExport may have already been triggered.
// Deduplication is done at the tq.Tasks level using DeduplicationKey.
type ExportSchedule struct {
	// Key is derived for the tasksbqpb.ExportType. See exportScheduleKey.
	Key *datastore.Key `gae:"$key"`

	// NextExport is a timestamp which represents the newest known export state
	// time which has been created.
	NextExport time.Time `gae:",noindex"`
}

func (t ExportType) exportScheduleKey(ctx context.Context) *datastore.Key {
	return datastore.NewKey(ctx, "bq.ExportSchedule", string(t), 0, nil)
}

// exportDuration is the amount of seconds of data to be exported by the
// taskqueue.
const exportDuration = 15 * time.Second
