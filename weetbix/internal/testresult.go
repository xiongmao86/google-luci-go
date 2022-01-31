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

package weetbix

import (
	"time"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"
)

// TestResult represents a test result.
type TestResult struct {
	TestID string
	// id is a unique ID for the result.
	ID              string
	Variant         string
	SoftwareVersion string
	FailureReason   string
	CL              string
	CQRunID         string
	Passed          bool
	ShardID         string
	AttemptInShard  int
	AttemptInBuild  int
	ClusterIDs      []int
	StartedTime     time.Time
	FinishTime      time.Time
	PartitionDate   time.Time
}

func (tr *TestResult) Save() (row map[string]bigquery.Value, insertID string, err error) {
	row = make(map[string]bigquery.Value)
	row["ID"] = tr.ID
	row["TestID"] = tr.TestID
	row["Variant"] = tr.Variant
	row["SoftwareVersion"] = tr.SoftwareVersion
	row["FailureReason"] = tr.FailureReason
	row["CL"] = tr.CL
	row["CQRunID"] = tr.CQRunID
	row["Passed"] = tr.Passed
	row["ShardID"] = tr.ShardID
	row["AttemptInShard"] = tr.AttemptInShard
	row["AttemptInBuild"] = tr.AttemptInBuild
	row["ClusterIDs"] = tr.ClusterIDs
	row["StartedTime"] = civil.DateTimeOf(tr.StartedTime)
	row["FinishTime"] = civil.DateTimeOf(tr.FinishTime)
	row["PartitionDate"] = civil.DateOf(tr.PartitionDate)
	return row, tr.ID, nil
}
