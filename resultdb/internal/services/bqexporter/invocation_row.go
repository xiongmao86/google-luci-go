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

package bqexporter

import (
	"context"
	"time"
)

var invocationRowSchema bigquery.Schema

const (
	invocationRowMessage = "luci.resultdb.bq.InvocationRow"

	// Row size limit is 5MB according to
	// https://cloud.google.com/bigquery/quotas#streaming_inserts
	// Split invocation content into 4MB shards if it's too large.
	contentShardSize = 4e6
)

func init() {
	var err error
	if invocationRowSchema, err = generateInvocationRowSchema(); err != nil {
		panic(err)
	}
}

func generateInvocationRowSchema() (schema bigquery.Schema, err error) {
}
