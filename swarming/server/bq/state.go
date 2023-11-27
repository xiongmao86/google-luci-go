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

type ExportSchedule struct {
	// Key is derived for the table name.
	Key *datastore.Key `gae:"$key"`

	// NextExport is a timestamp which represents the newest known export state time
	// which has been created.
	NextExport time.Time `gae:"latest_export,noindex"`
}

func exportScheduleKey(ctx context.Context, tableName string) *datastore.Key {
	return datastore.NewKey(ctx, "GlobalExportState", tableName, 0, nil)
}

// ExportDuration is the amount of seconds of data to be exported by the taskqueue.
const ExportDuration = 15 * time.Second
