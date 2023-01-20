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

package testhistory

import (
	"bufio"
	"context"
	"log"
	"os"

	"cloud.google.com/go/bigquery"
	"go.chromium.org/luci/common/errors"
	"google.golang.org/api/iterator"
)

type Verdict struct {
	// The total number of test results that are part of the verdict.
	ResultCount int
	// The number of unexpected test results.
	UnexpectedResultCount int
	// The failure reasons fingerprints for the test. Each fingerprint
	// is represented as a number.
	FailureReasons []int64
	// Whether this verdict is testing a CL (impure test of the commit position).
	HasGerritChanges bool

	// The following fields are not persisted to disk; they are
	// for population by the evaluator.

	// FailureReasonIndex is the index of the first failure reason
	// of the verdict in the list of top failure reasons for the test history.
	// Used for models making categorical failure reason predictions.
	FailureReasonIndex int
	// ReasonPresence captures the presence/absence of failure
	// reasons in the verdict for models capable of predicting the
	// presence of multiple failure reasons in each verdict.
	// Each index into this array corresponds to a top failure reason.
	// The last index corresponds to the 'other' failure reason
	// (any reason not in the list of top reasons).
	ReasonPresence []bool
}

// CommitPosition represents the test results for a given source commit.
type CommitPosition struct {
	// The commit position number. This the number of commits since
	// the start of the branch.
	Position int
	// The number of verdicts with an unexpected test result.
	// This contains both flaky and unexpected test verdicts
	// (including unexpected skips.).
	// This may include exonerated test verdicts.
	HasUnexpectedCount int
	// The total number of verdicts.
	TotalCount int
	// The verdicts that were recorded at the commit position.
	Verdicts []Verdict
}

type TestHistory struct {
	TestID      string
	VariantHash string
	// The git host.
	Host string
	// The git project.
	Project string
	// The ref (e.g. branch) on which commits are numbered.
	Ref string
	// The results recorded at each commit position.
	CommitPositions []CommitPosition
}

const cacheFile = "testHistory.bin"

func FetchTestHistories(ctx context.Context) ([]TestHistory, error) {
	// Read from cache, if possible.
	file, err := os.OpenFile(cacheFile, os.O_RDONLY, 0)
	if os.IsNotExist(err) {
		log.Printf("Cached histories not found, fetching from BigQuery. This may take an hour or so...")
		// Cache does not exist, fetch from BigQuery.
		histories, err := QueryInterestingTestHistories(ctx)
		if err != nil {
			return nil, errors.Annotate(err, "querying test histories from BigQuery").Err()
		}

		writeFile, err := os.Create(cacheFile)
		if err != nil {
			return nil, err
		}
		defer writeFile.Close()

		// Buffer writes for performance, as the following method
		// makes a lot of small writes.
		w := bufio.NewWriter(writeFile)
		if err := writeTestHistories(w, histories); err != nil {
			return nil, errors.Annotate(err, "write test histories").Err()
		}
		if err := w.Flush(); err != nil {
			return nil, errors.Annotate(err, "flush test histories").Err()
		}
		return histories, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()

	// Buffer reads for performance.
	r := bufio.NewReader(file)
	return readTestHistories(r)
}

// QueryInterestingTestHistories reads the test history of interesting test histories
// from BigQuery. Such histories are 'interesting' because they have been identified
// by an algorithm as containing at least one changepoint.
func QueryInterestingTestHistories(ctx context.Context) ([]TestHistory, error) {
	client, err := bigquery.NewClient(ctx, "luci-analysis-dev")
	if err != nil {
		return nil, err
	}
	// Approximately 2 GB (logical) / 100k rows.
	query := client.Query(`
		SELECT
			TestID,
			VariantHash,
			Host,
			Project,
		    Ref,
			CommitPositions,
		FROM meiring_interest_test_histories
	`)
	query.DefaultProjectID = "luci-analysis-dev"
	query.DefaultDatasetID = "experiments"

	job, err := query.Run(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "running query").Err()
	}
	it, err := job.Read(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "reading query results").Err()
	}

	log.Printf("Reading results")
	var results []TestHistory
	for {
		var testHistory TestHistory
		err := it.Next(&testHistory)
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, errors.Annotate(err, "reading row").Err()
		}
		log.Printf("Reading row %v", len(results))
		results = append(results, testHistory)
	}
	return results, nil
}
