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
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/spanner"
	spandb "cloud.google.com/go/spanner/admin/database/apiv1"
	"go.chromium.org/luci/auth"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/hardcoded/chromeinfra"
	"golang.org/x/oauth2"
	"google.golang.org/api/option"
)

const (
	testResultTableName         = "TestResults"
	testResultClustersTableName = "TestResultClusters"
	chromeOSLabProject          = "google.com:chromeos-lab"
	destinationProject          = "google.com:cros-engprod-syd-experiments"
)

func tokenSource(ctx context.Context) (oauth2.TokenSource, error) {
	opts := chromeinfra.DefaultAuthOptions()
	opts.Scopes = append(spandb.DefaultAuthScopes(), bigquery.Scope)
	a := auth.NewAuthenticator(ctx, auth.SilentLogin, opts)
	if err := a.CheckLoginRequired(); err != nil {
		return nil, errors.Annotate(err, "please login with `luci-auth login -scopes %q`", strings.Join(opts.Scopes, " ")).Err()
	}
	return a.TokenSource()
}

func createSpannerClient(ctx context.Context, tokenSource oauth2.TokenSource) (*spanner.Client, error) {
	opts := []option.ClientOption{
		option.WithTokenSource(tokenSource),
	}
	dbName := fmt.Sprintf("%s/databases/%s", chromeinfra.TestSpannerInstance, "weetbix-meiring-exp1")
	db, err := spanner.NewClient(ctx, dbName, opts...)
	if err != nil {
		return nil, errors.Annotate(err, "failed to create Spanner client").Err()
	}
	return db, nil
}

func main() {

	ctx := context.Background()
	tokenSource, err := tokenSource(ctx)
	if err != nil {
		log.Fatal("Failed to create token source: ", err)
	}

	spannerDB, err := createSpannerClient(ctx, tokenSource)
	if err != nil {
		log.Fatal("Failed to create Spanner client: ", err)
		return
	}
	defer spannerDB.Close()

	testIds := queryTestIDs(ctx, spannerDB)
	c := make(chan string)

	go func() {
		for _, testId := range testIds {
			c <- testId
		}
		close(c)
	}()

	var wg sync.WaitGroup
	var totalRows int64
	startTime := time.Now()
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(threadNum int) {
			for {
				testId, ok := <-c
				if !ok {
					log.Printf("Exiting %v...", threadNum)
					wg.Done()
					return
				}
				log.Printf("Querying for %v in %v...", testId, threadNum)
				rowCount, err := queryTestResults(ctx, spannerDB, testId)
				if err != nil {
					log.Printf("Got error on %v: %v", threadNum, err)
				}
				totalRows += rowCount
			}
		}(i)
	}
	wg.Wait()

	log.Printf("Done, read %d total test results in %v", totalRows, time.Since(startTime))

}

func queryTestIDs(ctx context.Context, spannerDB *spanner.Client) []string {
	trans := spannerDB.ReadOnlyTransaction()
	defer trans.Close()
	q := trans.Query(ctx, spanner.NewStatement(`
		SELECT DISTINCT TestId FROM TestResults
		ORDER BY TestId ASC
		LIMIT 10000
	`))
	var testIds []string
	err := q.Do(func(r *spanner.Row) error {
		var testId string
		if err := r.Columns(&testId); err != nil {
			return err
		}
		testIds = append(testIds, testId)
		return nil
	})
	log.Printf("Got %v rows", len(testIds))
	if err != nil {
		fmt.Printf("Error querying Test IDs: %v", err)
		return nil
	}
	return testIds
}

func queryTestResults(ctx context.Context, spannerDB *spanner.Client, testId string) (int64, error) {
	trans := spannerDB.ReadOnlyTransaction()
	defer trans.Close()
	stmt := spanner.NewStatement(`
		SELECT TestId, Id, Variant, SoftwareVersion, Cl, CqRunId, Passed, ShardId, AttemptInShard, AttemptInBuild, SingleClusterId FROM TestResults
		WHERE TestId = @test_id
		LIMIT 10000
	`)
	stmt.Params["test_id"] = testId
	q := trans.Query(ctx, stmt)

	var count int64
	if err := q.Do(func(r *spanner.Row) error {
		count++
		return nil
	}); err != nil {
		return 0, err
	}
	return count, nil
}
