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
	"fmt"
	"math/rand"

	"github.com/google/uuid"
)

// GenerateTestResults generates sample test results for a build testing
// the given cl and software version.
func GenerateTestResultsForBuild(r *rand.Rand, cl string, softwareVersion string) []*TestResult {
	var result []*TestResult
	for cq := 0; cq < 2; cq++ {
		cqRunID := uuid.New()
		for shard := 0; shard < 10; shard++ {
			for shardTry := 0; shardTry < 2; shardTry++ {
				shardID := uuid.New()
				for test := 0; test < 10; test++ {
					for testTry := 0; testTry < 2; testTry++ {
						result = append(result, &TestResult{
							ID:              uuid.New().String(),
							TestID:          fmt.Sprintf("shard_%v_test_%v", shard, test),
							Variant:         "variant",
							SoftwareVersion: softwareVersion,
							FailureReason:   "Example failure reason.",
							CL:              cl,
							CQRunID:         cqRunID.String(),
							Passed:          false,
							ShardID:         shardID.String(),
							AttemptInShard:  testTry,
							AttemptInBuild:  shardTry*2 + testTry,
							ClusterIDs:      GenerateClusterIDs(r),
						})
					}
				}
			}
		}
	}
	return result
}

func GenerateClusterIDs(r *rand.Rand) []int {
	clusterOne := generateClusterID(r)
	clusterTwo := generateClusterID(r)
	if clusterOne != clusterTwo {
		return []int{clusterOne, clusterTwo}
	}
	return []int{clusterOne}
}

func generateClusterID(r *rand.Rand) int {
	result := r.Int31n(1000)
	if result <= 100 {
		// One cluster with 10% of test failures
		return 1
	} else if result <= 150 {
		// One cluster with 5% of test failures
		return 2
	} else if result <= 180 {
		// One cluster with 3% of test failures
		return 3
	} else if result <= 190 {
		// One cluster with 1% of test failures
		return 4
	} else if result <= 200 {
		// One cluster with 1% of test failures
		return 5
	}
	// Other clusters with 0.1% each
	return int(result)
}
