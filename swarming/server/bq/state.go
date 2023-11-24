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
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"time"

	"go.chromium.org/luci/gae/service/datastore"
)

type ExportState struct {
	// Extra are entity properties that didn't match any declared ones below.
	//
	// Should normally be empty.
	Extra datastore.PropertyMap `gae:"-,extra"`

	// Key is derived from the start time, export duration and table_name.
	Key *datastore.Key `gae:"$key"`

	// Created is the time when the export state was first created.
	Created time.Time `gae:"created"`

	// Start is the beginning of the range of timestamps from which to export.
	Start time.Time `gae:"start,noindex"`

	// Duration is the time in seconds which this export state is responsible
	// for exporting.
	Duration time.Duration `gae:"duration,noindex"`

	// TableName is the name of the bigquery table which the export state will send
	// data too.
	TableName string `gae:"table_name,noindex"`

	// WriteStreamName is the name of the current WriteStream being exported too.
	WriteStreamName string `gae:"write_stream_name,noindex"`
}

func ExportStateKey(ctx context.Context, start time.Time, duration time.Duration, tableName string) *datastore.Key {
	text := fmt.Sprintf("%s:%d:%d", tableName, start.Unix(), duration)
	h := sha256.Sum256([]byte(text))
	// We only care about the first 8 bytes. Smallish number of export states
	// means we probably won't have any duplicates..
	id := int64(binary.BigEndian.Uint64(h[0:8]))
	return datastore.NewKey(ctx, "ExportState", tableName, id, nil)
}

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
