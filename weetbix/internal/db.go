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

import "cloud.google.com/go/spanner"

const (
	testResultTableName         = "TestResults"
	testResultClustersTableName = "TestResultClusters"
)

func InsertTestResult(tr *TestResult) []*spanner.Mutation {
	columns := []string{"TestId", "Id", "Variant", "SoftwareVersion",
		"FailureReason", "Cl", "CqRunId", "Passed", "ShardId",
		"AttemptInShard", "AttemptInBuild", "SingleClusterId",
	}
	clusterColumns := []string{"TestId", "Id", "ClusterId"}
	var m []*spanner.Mutation
	m = append(m, spanner.Insert(testResultTableName, columns, []interface{}{
		tr.TestID, tr.ID, tr.Variant, tr.SoftwareVersion,
		tr.FailureReason, tr.CL, tr.CQRunID, tr.Passed, tr.ShardID,
		tr.AttemptInShard, tr.AttemptInBuild, tr.ClusterIDs[0],
	}))
	for _, clusterID := range tr.ClusterIDs {
		m = append(m, spanner.Insert(testResultClustersTableName, clusterColumns, []interface{}{
			tr.TestID, tr.ID, clusterID,
		}))
	}

	return m
}
