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

package main

import (
	"context"
	"log"
	"math/rand"
	"sort"
	"sync"
	"time"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/spanner"
	"github.com/pborman/uuid"
	"go.chromium.org/luci/common/errors"
	query "go.chromium.org/luci/weetbix/bigquery"
	weetbix "go.chromium.org/luci/weetbix/internal"
	"golang.org/x/oauth2"
	"google.golang.org/api/option"
)

func doLoad() {

	ctx := context.Background()
	tokenSource, err := tokenSource(ctx)
	if err != nil {
		log.Fatal("Failed to create token source: ", err)
	}

	// Uncomment if you want to load into Spanner.
	// spannerDB, err := createSpannerClient(ctx, tokenSource)
	// if err != nil {
	// 	log.Fatal("Failed to create Spanner client: ", err)
	// 	return
	// }
	// defer spannerDB.Close()

	bigQuerySource, err := createBigQueryClient(ctx, chromeOSLabProject, tokenSource)
	if err != nil {
		log.Fatal("Failed to create BigQuery client: ", err)
		return
	}
	defer bigQuerySource.Close()

	bigQueryDest, err := createBigQueryClient(ctx, destinationProject, tokenSource)
	if err != nil {
		log.Fatal("Failed to create BigQuery dest client: ", err)
		return
	}
	defer bigQueryDest.Close()

	// if err := createBigQueryOutputTable(ctx, bigQueryDest); err != nil {
	// 	log.Fatal("Failed to create output table: ", err)
	// 	return
	// }

	for pastDays := 4; pastDays <= 120; pastDays++ {
		d := time.Now().Add(time.Hour * time.Duration(-24*pastDays))
		err = loadAndInsertDay(ctx, d, bigQuerySource, func(ctx context.Context, r *rand.Rand, results []query.CIResult) error {
			// Or change to insertIntoSpanner.
			return insertIntoBigQuery(ctx, bigQueryDest, r, results)
		})
		if err != nil {
			log.Fatal("Failed to load and insert data: ", err)
			return
		}
	}
}

func createBigQueryClient(ctx context.Context, projectID string, tokenSource oauth2.TokenSource) (*bigquery.Client, error) {
	opts := []option.ClientOption{
		option.WithTokenSource(tokenSource),
	}
	db, err := bigquery.NewClient(ctx, projectID, opts...)
	if err != nil {
		return nil, errors.Annotate(err, "failed to create Spanner client").Err()
	}
	return db, nil
}

func createBigQueryOutputTable(ctx context.Context, bigQuery *bigquery.Client) error {
	schema := bigquery.Schema{
		{Name: "TestID", Type: bigquery.StringFieldType, Required: true},
		{Name: "ID", Type: bigquery.StringFieldType, Required: true},
		{Name: "Variant", Type: bigquery.StringFieldType, Required: true},
		{Name: "SoftwareVersion", Type: bigquery.StringFieldType, Required: true},
		{Name: "FailureReason", Type: bigquery.StringFieldType},
		{Name: "CL", Type: bigquery.StringFieldType},
		{Name: "CQRunID", Type: bigquery.StringFieldType},
		{Name: "Passed", Type: bigquery.BooleanFieldType, Required: true},
		{Name: "ShardID", Type: bigquery.StringFieldType, Required: true},
		{Name: "AttemptInShard", Type: bigquery.IntegerFieldType, Required: true},
		{Name: "AttemptInBuild", Type: bigquery.IntegerFieldType, Required: true},
		{Name: "ClusterIDs", Type: bigquery.IntegerFieldType, Repeated: true},
		{Name: "StartedTime", Type: bigquery.DateTimeFieldType, Required: true},
		{Name: "FinishTime", Type: bigquery.DateTimeFieldType, Required: true},
		{Name: "PartitionDate", Type: bigquery.DateFieldType, Required: true},
	}
	metaData := &bigquery.TableMetadata{
		Name:        "Weetbix Experimental Dataset",
		Schema:      schema,
		Description: "Dataset to evaluate performance",
		TimePartitioning: &bigquery.TimePartitioning{
			Type:  bigquery.DayPartitioningType,
			Field: "PartitionDate",
		},
	}
	tableRef := bigQuery.Dataset("weetbix_exp1").Table("test_results")
	if err := tableRef.Create(ctx, metaData); err != nil {
		return err
	}
	return nil
}

type TestResults struct {
	results []query.CIResult
}

func (tr *TestResults) Len() int {
	return len(tr.results)
}

func (tr *TestResults) Less(i, j int) bool {
	return tr.results[i].Test < tr.results[j].Test
}
func (tr *TestResults) Swap(i, j int) {
	tmp := tr.results[i]
	tr.results[i] = tr.results[j]
	tr.results[j] = tmp
}

type InsertTask struct {
	inputOrder     int
	executionOrder int
	chunk          []query.CIResult
}

func loadAndInsertDay(ctx context.Context, d time.Time, bigQuery *bigquery.Client, insert func(ctx context.Context, r *rand.Rand, results []query.CIResult) error) error {
	var dayResults []query.CIResult
	inserts, err := loadDay(ctx, d, func(ctx context.Context, results []query.CIResult) error {
		dayResults = append(dayResults, results...)
		return nil
	}, bigQuery)

	if err != nil {
		return errors.Annotate(err, "failed to load data").Err()
	}
	// Sort by test name for efficient insertion of chunks.
	sort.Sort(&TestResults{dayResults})

	// Prepare tasks to do.
	var tasks []InsertTask
	const uploadChunkSize = 5
	chunks := ((len(dayResults) + (uploadChunkSize - 1)) / uploadChunkSize)
	for c := 0; c < chunks; c++ {
		limit := ((c + 1) * uploadChunkSize)
		if limit > len(dayResults) {
			limit = len(dayResults)
		}
		chunk := dayResults[c*uploadChunkSize : limit]
		tasks = append(tasks, InsertTask{len(tasks), 0, chunk})
	}

	// Shuffle them
	rand.Shuffle(len(tasks), func(i, j int) {
		tmp := tasks[i]
		tasks[i] = tasks[j]
		tasks[j] = tmp
	})

	tasksChan := make(chan InsertTask)

	var wg sync.WaitGroup
	var waitError error
	var errCount int
	startTime := time.Now()

	go func() {
		for i, t := range tasks {
			t.executionOrder = i
			tasksChan <- t
		}
		log.Print("All chunks piped")
		close(tasksChan)
	}()

	const numThreads = 100
	const maxErrors = 100
	for i := 0; i < numThreads; i++ {
		wg.Add(1)
		go func() {
			r := rand.New(rand.NewSource(0))
			for {
				job, ok := <-tasksChan
				if !ok || errCount >= maxErrors {
					wg.Done()
					return
				}
				err := insert(ctx, r, job.chunk)
				if err != nil {
					waitError = err
					errCount++
					log.Printf("%v: Error on partition with execution order = %v: %v", d.Format("20160102"), job.executionOrder, err)
				} else {
					log.Printf("%v: done partition with execution order = %v/%v, starting at %v", d.Format("20060102"), job.executionOrder, len(tasks), job.chunk[0].Test)
				}
			}
		}()
	}
	wg.Wait()

	log.Printf("Done, inserted %d total test results in %v (with %v errors)", inserts, time.Now().Sub(startTime), errCount)
	if errCount >= maxErrors {
		return waitError
	}
	return nil
}

func loadDay(ctx context.Context, d time.Time, insert func(ctx context.Context, results []query.CIResult) error, bq *bigquery.Client) (int, error) {
	inserts := 0
	const batchSize = 5000
	checkpointID := query.CheckpointID(0)

	for {
		results, err := query.TestResults(ctx, bq, checkpointID, d, batchSize)
		if err == query.ErrNoTestResults {
			break
		}
		if err != nil {
			return inserts, errors.Annotate(err, "failed to get test results from table").Err()
		}

		log.Printf("Read %d test results", len(results))

		if len(results) > 0 {
			if err := insert(ctx, results); err != nil {
				return inserts, errors.Annotate(err, "failed to insert test results").Err()
			}
			inserts += len(results)
		}

		log.Printf("Successfully inserted %d total test results", inserts)

		mostRecentUniqueID := results[len(results)-1].UniqueID
		checkpointID = query.CheckpointID(mostRecentUniqueID)

		// Results less than maximum batch size indicating we have finished reading.
		if len(results) < batchSize {
			break
		}
	}
	return inserts, nil
}

func insertIntoBigQuery(ctx context.Context, c *bigquery.Client, r *rand.Rand, results []query.CIResult) error {
	inserts := prepareTestResults(r, results)
	tableRef := c.Dataset("weetbix_exp1").Table("test_results")
	inserter := tableRef.Inserter()
	if err := inserter.Put(ctx, inserts); err != nil {
		return errors.Annotate(err, "failed to call inserter.Put").Err()
	}
	return nil
}

func insertIntoSpanner(ctx context.Context, s *spanner.Client, r *rand.Rand, results []query.CIResult) error {
	inserts := prepareTestResults(r, results)
	var m []*spanner.Mutation
	for _, tr := range inserts {
		m = append(m, weetbix.InsertTestResult(tr)...)
	}
	_, err := s.Apply(ctx, m)
	return err
}

func prepareTestResults(r *rand.Rand, results []query.CIResult) []*weetbix.TestResult {
	var trs []*weetbix.TestResult

	for i := 0; i < 10; i++ {
		cqID := uuid.New()
		for j := 0; j < 2; j++ {
			shardID := uuid.New()
			for k := 0; k < 5; k++ {
				for _, in := range results {
					trs = append(trs, &weetbix.TestResult{
						ID:              uuid.New(),
						TestID:          in.Test,
						Variant:         in.Board.String(),
						SoftwareVersion: in.BuildVersion.String(),
						FailureReason:   in.Reason.String(),
						CL:              in.TaskID.String(),
						CQRunID:         cqID,
						Passed:          false,
						ShardID:         shardID,
						AttemptInShard:  k,
						AttemptInBuild:  (j * 5) + k,
						ClusterIDs:      weetbix.GenerateClusterIDs(r),
						StartedTime:     in.StartedTime,
						FinishTime:      in.FinishedTime,
						PartitionDate:   in.PartitionDate,
					})
				}
			}
		}
	}
	return trs
}

// func write(ctx context.Context, client *spanner.Client, r *rand.Rand, commitPos int) error {
// 	cl := fmt.Sprintf("chromium:%v", r.Int31n(100000000))
// 	trs := weetbix.GenerateTestResultsForBuild(r, cl, fmt.Sprintf("#%v", commitPos))
// 	var m []*spanner.Mutation
// 	for _, tr := range trs {
// 		m = append(m, weetbix.InsertTestResult(tr)...)
// 	}
// 	_, err := client.Apply(ctx, m)
// 	return err
// }
