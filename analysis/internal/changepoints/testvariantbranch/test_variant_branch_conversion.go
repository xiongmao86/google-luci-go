// Copyright 2023 The LUCI Authors.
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

package testvariantbranch

import (
	"sort"

	"go.chromium.org/luci/common/errors"
	rdbpb "go.chromium.org/luci/resultdb/proto/v1"

	"go.chromium.org/luci/analysis/internal/changepoints/inputbuffer"
	"go.chromium.org/luci/analysis/internal/changepoints/sources"
	"go.chromium.org/luci/analysis/internal/ingestion/resultdb"
	"go.chromium.org/luci/analysis/internal/tasks/taskspb"
	pb "go.chromium.org/luci/analysis/proto/v1"
)

// ToRuns converts a test verdict to a set of runs for the
// input buffer.
// The runs in verdict details are ordered by:
// - UnexpectedCount, descendingly, then
// - ExpectedCount, descendingly.
func ToRuns(tv *rdbpb.TestVariant, payload *taskspb.IngestTestVerdicts, duplicateMap map[string]bool, src *pb.Sources) ([]inputbuffer.Run, error) {
	commitPosition := sources.CommitPosition(src)
	hour := payload.PartitionTime.AsTime()

	// runData maps invocation name to run data.
	runData := map[string]inputbuffer.Run{}
	for _, r := range tv.Results {
		tr := r.GetResult()
		invocationName, err := resultdb.InvocationFromTestResultName(tr.Name)
		if err != nil {
			return nil, errors.Annotate(err, "invocation from test result name").Err()
		}
		_, isDuplicate := duplicateMap[invocationName]
		if isDuplicate {
			// Do not ingest duplicate runs. They cannot be used for changepoint analysis
			// as they distort counts of independent events in the segment statistics.
			continue
		}

		var run inputbuffer.Run
		run, ok := runData[invocationName]
		if !ok {
			run = inputbuffer.Run{
				CommitPosition: commitPosition,
				Hour:           hour,
			}
		}

		if tr.Expected {
			if tr.Status == rdbpb.TestStatus_PASS {
				run.Expected.PassCount++
			}
			if tr.Status == rdbpb.TestStatus_FAIL {
				run.Expected.FailCount++
			}
			if tr.Status == rdbpb.TestStatus_CRASH {
				run.Expected.CrashCount++
			}
			if tr.Status == rdbpb.TestStatus_ABORT {
				run.Expected.AbortCount++
			}
		} else {
			if tr.Status == rdbpb.TestStatus_PASS {
				run.Unexpected.PassCount++
			}
			if tr.Status == rdbpb.TestStatus_FAIL {
				run.Unexpected.FailCount++
			}
			if tr.Status == rdbpb.TestStatus_CRASH {
				run.Unexpected.CrashCount++
			}
			if tr.Status == rdbpb.TestStatus_ABORT {
				run.Unexpected.AbortCount++
			}
		}
		runData[invocationName] = run
	}

	result := make([]inputbuffer.Run, 0, len(runData))
	for _, run := range runData {
		result = append(result, run)
	}
	// Sort the run to make a stable order.
	sort.Slice(result, func(i, j int) bool {
		runI, runJ := result[i], result[j]

		// Then sort by any differences in unexpected counts.
		if runI.Unexpected != runJ.Unexpected {
			return isCountSortLess(runI.Unexpected, runJ.Unexpected)
		}
		// Then sort by any differences in expected counts.
		if runI.Expected != runJ.Expected {
			return isCountSortLess(runI.Expected, runJ.Expected)
		}
		// Equal.
		return false
	})
	return result, nil
}

// isCountSortLess defines a sort order over ResultCounts
// by:
// - PassCount, then
// - FailCount, then
// - CrashCount, then
// - AbortCount.
func isCountSortLess(a, b inputbuffer.ResultCounts) bool {
	if a.PassCount != b.PassCount {
		return a.PassCount < b.PassCount
	}
	if a.FailCount != b.FailCount {
		return a.FailCount < b.FailCount
	}
	if a.CrashCount != b.CrashCount {
		return a.CrashCount < b.CrashCount
	}
	if a.AbortCount != b.AbortCount {
		return a.AbortCount < b.AbortCount
	}
	return false
}
