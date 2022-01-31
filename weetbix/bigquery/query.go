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

// Package query contains the logic to query the stainless datasets and tables.
package query

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"cloud.google.com/go/bigquery"
	"google.golang.org/api/iterator"
)

// CIResult defines individual test results from the ChromeOS CI Results table.
type CIResult struct {
	// The UniqueID of the CI result.
	UniqueID int64
	// The test name, e.g. tast.crostini.Webserver.dlc_stretch_stable
	Test string
	// The status of the underlying test, e.g. GOOD
	Status string
	// The reason the test failed, this could be a stack trace or
	// the failure message described by the failed test.
	Reason bigquery.NullString
	// The URL to the task.
	TaskURL string
	// The ID of the task typically associated with a swarming task, e.g. 51e08ad264c0ba10.
	TaskID bigquery.NullString
	// The time the test started executing.
	StartedTime time.Time
	// The time the test finished executing.
	FinishedTime time.Time
	// The board the test ran on, e.g. kukui
	Board bigquery.NullString
	// The ChromeOS version the test ran on, e.g. R91-13855.0.0
	BuildVersion bigquery.NullString
	// Hostname is the host value of the DUT the test was ran on, e.g. chromeos6-row4-rack24-host21
	Hostname bigquery.NullString
	// Date of the partition being read.
	PartitionDate time.Time
}

// CheckpointID is the ID that denotes the start of a batch.
type CheckpointID int64

const (
	// NoCheckpoint indicates to start the query from the largest ID available.
	// This will be the most recent when ordering by tko_test_id.
	NoCheckpoint       = CheckpointID(math.MaxInt64)
	chromeOSLabProject = "google.com:chromeos-lab"
)

// ErrNoTestResults indicates there are no more results for a query.
var ErrNoTestResults = errors.New("no test results returned")

// TestResults retrieves the list of test results.
// checkpointID is the ID that starts the query up until either results exhausted or batchSize reached.
// batchSize is the number of results to return in one query.
func TestResults(ctx context.Context, bc *bigquery.Client, checkpointID CheckpointID, d time.Time, batchSize int) ([]CIResult, error) {
	// Query parameters cannot be used in place of table names.
	queryString := testResultsQueryString("ci_results")

	query := bc.Query(queryString)
	query.Parameters = []bigquery.QueryParameter{
		{
			Name:  "batchSize",
			Value: batchSize,
		},
		{
			Name:  "checkpointID",
			Value: checkpointID,
		},
		{
			Name:  "checkpointDate",
			Value: d.Format("20060102"),
		},
	}

	iter, err := query.Read(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to read the test results: %v", err)
	}

	var testResults []CIResult
	for {
		var row CIResult
		err := iter.Next(&row)
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed reading the result: %v", err)
		}

		if row.TaskID.Valid {
			row.TaskURL = taskURL(row.TaskID.String())
		}
		row.PartitionDate = d

		testResults = append(testResults, row)
	}

	if len(testResults) == 0 {
		return testResults, ErrNoTestResults
	}

	return testResults, nil
}

// TODO(benreich): Investigate if other servers are used here (i.e. chromeos-swarming.appsport.com)
func taskURL(taskID string) string {
	return fmt.Sprintf("https://luci-milo.appspot.com/swarming/task/%s?server=chromeos-swarming.appspot.com", taskID)
}

func testResultsQueryString(dataset string) string {
	return fmt.Sprintf(`SELECT
  unnested_test.test AS Test,
  unnested_test.tko_test_id AS UniqueID,
	unnested_test.started_time AS StartedTime,
  unnested_test.finished_time AS FinishedTime,
  unnested_test.status AS Status,
  unnested_test.reason AS Reason,
	unnested_test.hostname As Hostname,
  task_id AS TaskID,
	board AS Board,
	build_version AS BuildVersion
FROM
	`+"`%s.tko_jobs*`"+` AS results
CROSS JOIN
  UNNEST(results.tests) AS unnested_test
WHERE
  # Exclusion list, denotes various parent tasks that kick off the tests.
	NOT REGEXP_CONTAINS(unnested_test.test, '^(CLIENT_JOB([.][0-9]+)?|SERVER_JOB|boot[.][0-9]+)$')
	AND unnested_test.test IS NOT NULL
	AND unnested_test.status IS NOT NULL
	# Not indicative of fail, filter out to avoid noise.
	AND unnested_test.status NOT IN ('RUNNING', 'NOT_RUN', 'TEST_NA', 'NOSTATUS', 'GOOD', 'WARN', 'ALERT')
	AND unnested_test.finished_time IS NOT NULL
	AND unnested_test.started_time IS NOT NULL
	AND unnested_test.tko_test_id > @checkpointID
	# Only search tables with a date suffix for today and yesterday.
	AND _TABLE_SUFFIX = @checkpointDate
ORDER BY
  unnested_test.tko_test_id ASC
LIMIT
  @batchSize`, dataset)
}
