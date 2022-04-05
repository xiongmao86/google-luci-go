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
	"encoding/hex"
	"fmt"
	"log"
	"math/rand"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/spanner"
	spandb "cloud.google.com/go/spanner/admin/database/apiv1"
	"golang.org/x/oauth2"
	"google.golang.org/api/option"
	sppb "google.golang.org/genproto/googleapis/spanner/v1"

	"go.chromium.org/luci/auth"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/hardcoded/chromeinfra"
)

const PARALLEL_WORKERS = 60

func tokenSource(ctx context.Context) (oauth2.TokenSource, error) {
	opts := chromeinfra.DefaultAuthOptions()
	opts.Scopes = spandb.DefaultAuthScopes()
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
	dbName := "projects/luci-resultdb/instances/prod/databases/luci-resultdb"
	//dbName := "projects/chops-spanner-testing/instances/testing/databases/luci-resultdb-staging"
	db, err := spanner.NewClient(ctx, dbName, opts...)
	if err != nil {
		return nil, errors.Annotate(err, "failed to create Spanner client").Err()
	}
	return db, nil
}

// KeyRange represents a range of invocations.
type KeyRange struct {
	// The starting invocation (inclusive lower bound).
	// To query from the start of the table, leave blank.
	Start string
	// The end invocation (exclusive upper bound).
	// To query to the end of the table, leave blank.
	End string
}

func main() {
	ctx := context.Background()
	tokenSource, err := tokenSource(ctx)
	if err != nil {
		log.Fatal("Failed to create token source: ", err)
	}

	spannerClient, err := createSpannerClient(ctx, tokenSource)
	if err != nil {
		log.Fatal("Failed to create Spanner client: ", err)
		return
	}
	defer spannerClient.Close()

	c := make(chan KeyRange)
	go func() {
		keyRanges := generateKeyRanges()
		for _, kr := range keyRanges {
			c <- kr
		}
		close(c)
	}()

	log.Println("CSV Data follows.")
	fmt.Println("Start,End,RowCount,TotalBytes,Duration,Error")
	var wg sync.WaitGroup
	for i := 0; i < PARALLEL_WORKERS; i++ {
		wg.Add(1)
		go func() {
			for {
				kr, ok := <-c
				if !ok {
					// No more work to do.
					wg.Done()
					return
				}
				queryTestResults(ctx, spannerClient, kr)
			}
		}()
	}
	wg.Wait()
	log.Printf("Done.")
}

func queryTestResults(ctx context.Context, client *spanner.Client, kr KeyRange) {
	sql := `
	SELECT
		COUNT(*) as RowCount,
		SUM(LENGTH(InvocationId) + 8) +
		SUM(LENGTH(TestId) + 8) +
		SUM(LENGTH(ResultId) + 8) +
		SUM(12 + 8) +
		SUM(LENGTH(FailureReason)) +
		SUM(1 + 8) +
		SUM(8 + 8) +
		SUM(12 + 8) +
		SUM(8 + 8) +
		SUM(LENGTH(SummaryHTML) + 8) +
		SUM((SELECT SUM(LENGTH(v) + 8) FROM UNNEST(Tags) v)) +
		SUM(LENGTH(TestMetadata) + 8) +
		SUM((SELECT SUM(LENGTH(v) + 8) FROM UNNEST(Variant) v)) +
		SUM(LENGTH(VariantHash)) +
		SUM(IF(IsUnexpected IS NOT NULL,LENGTH(InvocationId) + 8, 0)) +
		SUM(IF(IsUnexpected IS NOT NULL,LENGTH(TestId) + 8, 0)) +
		SUM(IF(IsUnexpected IS NOT NULL,1 + 8, 0)) +
		SUM(IF(IsUnexpected IS NOT NULL,LENGTH(VariantHash) + 8, 0)) +
		SUM(IF(IsUnexpected IS NOT NULL,(SELECT SUM(LENGTH(v) + 8) FROM UNNEST(Variant) v), 0)) as TotalBytes
	FROM TestResults
	WHERE TRUE`

	params := make(map[string]interface{})
	if kr.Start != "" {
		sql += " AND InvocationId >= @startInvocation"
		params["startInvocation"] = kr.Start
	}
	if kr.End != "" {
		sql += " AND InvocationId < @endInvocation"
		params["endInvocation"] = kr.End
	}
	stmt := spanner.NewStatement(sql)
	stmt.Params = params

	start := time.Now()
	txn := client.Single()
	defer txn.Close()
	it := txn.QueryWithOptions(ctx, stmt, spanner.QueryOptions{
		Priority: sppb.RequestOptions_PRIORITY_LOW,
	})
	var rowCount spanner.NullInt64
	var totalBytes spanner.NullInt64
	err := it.Do(func(r *spanner.Row) error {
		if err := r.ColumnByName("RowCount", &rowCount); err != nil {
			return err
		}
		if err := r.ColumnByName("TotalBytes", &totalBytes); err != nil {
			return err
		}
		return nil
	})

	duration := time.Since(start)
	if err != nil {
		fmt.Printf("%s,%s,,,%s,%q\n", kr.Start, kr.End, duration.String(), err)
	} else {
		fmt.Printf("%s,%s,%v,%v,%s,\n", kr.Start, kr.End, rowCount.Int64, totalBytes.Int64, duration.String())
	}
}

func generateKeyRanges() []KeyRange {
	var result []KeyRange
	previousEnd := ""
	// Generate the sequence of keyranges
	// ["", "001"[
	// ["001", "002"[
	// ["002", "003"[, ...
	// ["ffe", "fff"[,
	// ["fff", ""[
	for i := 1; i < 4096; i++ {
		b := []byte{byte(i / 256), byte(i % 256)}
		// Converts the two bytes to a four-character hexadecimal
		// value, then drops the first character (which will always be
		// zero) to get the key range end, e.g. "001" ... "fff".
		end := hex.EncodeToString(b)[1:]

		result = append(result, KeyRange{
			Start: previousEnd,
			End:   end,
		})
		previousEnd = end
	}
	result = append(result, KeyRange{
		Start: previousEnd,
		End:   "",
	})
	// Shuffle the key ranges to try and load balance the requests
	// across the Spanner cluster.
	rand.Seed(0)
	rand.Shuffle(len(result), func(i, j int) {
		result[i], result[j] = result[j], result[i]
	})
	return result
}
