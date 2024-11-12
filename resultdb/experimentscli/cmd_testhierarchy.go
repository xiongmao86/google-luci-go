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

package experimentscli

import (
	"context"
	"fmt"
	"math/bits"
	"strconv"
	"strings"
	"time"

	"cloud.google.com/go/spanner"
	"github.com/maruel/subcommands"
	"google.golang.org/api/iterator"

	"go.chromium.org/luci/common/cli"
	"go.chromium.org/luci/common/data/text"
	"go.chromium.org/luci/common/errors"
)

const testHierarchyUsage = `test-hierarchy [flags]`

func cmdTestHierarchy(p Params) *subcommands.Command {
	return &subcommands.Command{
		UsageLine: testHierarchyUsage,
		ShortDesc: "test hierarchy experiments",
		LongDesc: text.Doc(`
			Runs experiments related to test hierarchy.
		`),
		CommandRun: func() subcommands.CommandRun {
			r := &hierarchyTests{}
			r.RegisterGlobalFlags(p)
			return r
		},
	}
}

type hierarchyTests struct {
	baseCommandRun

	// add parameters
}

func (r *hierarchyTests) parseArgs(args []string) error {
	if len(args) != 0 {
		return errors.Reason("usage: %s", testHierarchyUsage).Err()
	}

	return nil
}

func (r *hierarchyTests) Run(a subcommands.Application, args []string, env subcommands.Env) int {
	ctx := cli.GetContext(a, r, env)

	if err := r.parseArgs(args); err != nil {
		return r.done(err)
	}

	return r.done(r.hierarchyTests(ctx))
}

func (r *hierarchyTests) hierarchyTests(ctx context.Context) error {
	client, err := r.createSpannerClient(ctx)
	if err != nil {
		return err
	}
	defer client.Close()

	type Partitioning struct {
		Name      string
		WhereFunc func(i int) string
	}
	partitionings := []Partitioning{
		{
			Name:      "1 partition",
			WhereFunc: func(i int) string { return invocationPrefixCondition(i, 4) },
		},
		{
			Name:      "16 partitions",
			WhereFunc: func(i int) string { return invocationPrefixesCondition(i, 5, 16) },
		},
		{
			Name:      "256 partitions",
			WhereFunc: func(i int) string { return invocationPrefixesCondition(i, 6, 256) },
		},
		{
			Name: "916 partitions",
			WhereFunc: func(i int) string {
				// 212 * 16^-6 +(704 * 16^-7) = 256 * 16^-6 = 16^-4.
				return invocationPrefixesCondition(i, 6, 212) + " OR " + invocationPrefixesCondition(i+10000, 7, 704)
			},
		},
	}

	fmt.Println("Partitionings,i,Partitionable Agg Elapsed Secs,Non Partitionable Agg Elapsed Secs,Count Elapsed Secs,Count")
	for _, partitionings := range partitionings {
		//		fmt.Printf("Begin partitioning %q\n", partitionings.Name)
		for i := 0; i < 10; i++ {
			where := partitionings.WhereFunc(i)

			var err error
			var partitionableDuration time.Duration
			var nonPartitionableDuration time.Duration

			for j := 0; j < 2; j++ {
				if i%2 == j {
					partitionableAgg := generatePartitionableAggregationQuery(where)
					partitionableDuration, err = runQuery(ctx, client, partitionableAgg)
					if err != nil {
						return err
					}
				} else {
					nonPartitionableAgg := generateNonPartitionableAggregationQuery(where)
					nonPartitionableDuration, err = runQuery(ctx, client, nonPartitionableAgg)
					if err != nil {
						return err
					}
				}
			}

			count, countDuration, err := runCountQuery(ctx, client, where)
			if err != nil {
				return err
			}
			fmt.Printf("%s,%v,%v,%v,%v,%v\n", partitionings.Name, i, partitionableDuration.Seconds(), nonPartitionableDuration.Seconds(), countDuration.Seconds(), count)
		}
	}
	return nil
}

func generateCountQuery(whereClause string) spanner.Statement {
	return spanner.NewStatement(fmt.Sprintf(`SELECT COUNT(1) FROM TestResults WHERE %s`, whereClause))
}

func generatePartitionableAggregationQuery(whereClause string) spanner.Statement {
	sqlFormat := `
SELECT
  SUM(CountExpected) as CountExpected,
  SUM(CountUnexpectedlySkipped) as CountUnexpectedlySkipped,
  SUM(CountUnexpected) as CountUnexpected,
  SUM(CountFlaky) as CountFlaky,
  SUM(TestCases) as TestCases,
  COUNT(InvocationId) as Invocations
FROM (
  SELECT
    InvocationId,
    SUM(CountExpected) as CountExpected,
    SUM(CountUnexpectedlySkipped) as CountUnexpectedlySkipped,
    SUM(CountUnexpected) as CountUnexpected,
    SUM(CountFlaky) as CountFlaky,
    COUNT(TestId) as TestCases
  FROM (
    SELECT
      InvocationId,
      TestId,
      COUNTIF(Status = 'E') as CountExpected,
      COUNTIF(Status = 'US') as CountUnexpectedlySkipped,
      COUNTIF(Status = 'U') as CountUnexpected,
      COUNTIF(Status = 'F') as CountFlaky,
      COUNT(Status) as Total
    FROM (
      SELECT
        InvocationId,
        TestId,
        ResultId,
        CASE
        -- Exoneration missing
          WHEN UnexpectedCount = 0 THEN 'E' -- Expected
          WHEN SkipCount = UnexpectedCount AND SkipCount = Total THEN 'US' -- Unexpectedly Skipped
          WHEN UnexpectedCount = Total THEN 'U' -- Unexpected
          ELSE 'F'
        END as Status
      FROM
      (
        SELECT
          InvocationId,
          TestId,
          ResultId,
          COUNTIF(IsUnexpected) as UnexpectedCount,
          COUNTIF(Status = 5) as SkipCount,
          COUNT(TestId) as Total
        FROM TestResults
        WHERE %s
        GROUP BY 1, 2, 3
      )
    )
    GROUP BY 1, 2
  )
  GROUP BY 1
)`

	return spanner.NewStatement(fmt.Sprintf(sqlFormat, whereClause))
}

func generateNonPartitionableAggregationQuery(whereClause string) spanner.Statement {
	sqlFormat := `
SELECT
	SUM(CountExpected) as CountExpected,
	SUM(CountUnexpectedlySkipped) as CountUnexpectedlySkipped,
	SUM(CountUnexpected) as CountUnexpected,
	SUM(CountFlaky) as CountFlaky,
	COUNT(TestId) as TestCases
FROM (
	SELECT
		TestId,
		COUNTIF(Status = 'E') as CountExpected,
		COUNTIF(Status = 'US') as CountUnexpectedlySkipped,
		COUNTIF(Status = 'U') as CountUnexpected,
		COUNTIF(Status = 'F') as CountFlaky,
		COUNT(Status) as Total
	FROM (
		SELECT
			TestId,
			ResultId,
			CASE
			-- Exoneration missing
				WHEN UnexpectedCount = 0 THEN 'E' -- Expected
				WHEN SkipCount = UnexpectedCount AND SkipCount = Total THEN 'US' -- Unexpectedly Skipped
				WHEN UnexpectedCount = Total THEN 'U' -- Unexpected
				ELSE 'F'
			END as Status
		FROM
		(
			SELECT
				TestId,
				ResultId,
				COUNTIF(IsUnexpected) as UnexpectedCount,
				COUNTIF(Status = 5) as SkipCount,
				COUNT(TestId) as Total
			FROM TestResults
			WHERE %s
			GROUP BY 1, 2
		)
	)
	GROUP BY 1
)`

	return spanner.NewStatement(fmt.Sprintf(sqlFormat, whereClause))
}

func extractDuration(queryStats map[string]interface{}) (time.Duration, error) {
	var duration time.Duration
	elapsedTime := queryStats["elapsed_time"].(string)
	if before, ok := strings.CutSuffix(elapsedTime, " msecs"); ok {
		msec, err := strconv.ParseFloat(before, 64)
		if err != nil {
			return 0, err
		}
		duration = time.Duration(float64(time.Millisecond) * msec)
	} else if before, ok := strings.CutSuffix(elapsedTime, " secs"); ok {
		sec, err := strconv.ParseFloat(before, 64)
		if err != nil {
			return 0, err
		}
		duration = time.Duration(float64(time.Second) * sec)
	} else {
		panic("invalid elapsed time: " + elapsedTime)
	}
	return duration, nil
}

func runCountQuery(ctx context.Context, client *spanner.Client, whereClause string) (count int64, elapsed time.Duration, err error) {
	st := generateCountQuery(whereClause)
	iter := client.Single().QueryWithStats(ctx, st)
	for {
		row, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return 0, 0, err
		}
		if err := row.Column(0, &count); err != nil {
			return 0, 0, err
		}
	}
	duration, err := extractDuration(iter.QueryStats)
	if err != nil {
		return 0, 0, err
	}

	// Example stats:
	// Stat rows_scanned: 3134648
	// Stat rows_returned: 1
	// Stat locking_delay: 0 msecs
	// Stat cpu_time: 2.88 secs
	// Stat elapsed_time: 2.88 secs
	// Stat statistics_load_time: 0
	// Stat total_memory_peak_usage_byte: 35
	// Stat data_bytes_read: 770576139
	// Stat memory_usage_percentage: 0.000
	// Stat filesystem_delay_seconds: 14.9 msecs
	// Stat deleted_rows_scanned: 136757
	// Stat bytes_returned: 11
	// Stat runtime_creation_time: 0.29 msecs
	// Stat query_plan_creation_time: 2.74 msecs
	// Stat optimizer_version: 7
	// Stat query_text: SELECT COUNT(1) FROM TestResults WHERE STARTS_WITH(InvocationId, @InvPrefix)
	// Stat memory_peak_usage_bytes: 35
	// Stat optimizer_statistics_package: auto_20241022_18_07_56UTC
	// Stat remote_server_calls: 0/0
	return count, duration, nil
}

func runQuery(ctx context.Context, client *spanner.Client, st spanner.Statement) (elapsed time.Duration, err error) {
	iter := client.Single().QueryWithStats(ctx, st)
	for {
		_, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return 0, err
		}
	}
	duration, err := extractDuration(iter.QueryStats)
	if err != nil {
		return 0, err
	}
	// Example stats:
	// Stat rows_scanned: 3134648
	// Stat rows_returned: 1
	// Stat locking_delay: 0 msecs
	// Stat cpu_time: 2.88 secs
	// Stat elapsed_time: 2.88 secs
	// Stat statistics_load_time: 0
	// Stat total_memory_peak_usage_byte: 35
	// Stat data_bytes_read: 770576139
	// Stat memory_usage_percentage: 0.000
	// Stat filesystem_delay_seconds: 14.9 msecs
	// Stat deleted_rows_scanned: 136757
	// Stat bytes_returned: 11
	// Stat runtime_creation_time: 0.29 msecs
	// Stat query_plan_creation_time: 2.74 msecs
	// Stat optimizer_version: 7
	// Stat query_text: SELECT COUNT(1) FROM TestResults WHERE STARTS_WITH(InvocationId, @InvPrefix)
	// Stat memory_peak_usage_bytes: 35
	// Stat optimizer_statistics_package: auto_20241022_18_07_56UTC
	// Stat remote_server_calls: 0/0
	// fmt.Printf("Got %v (%v elapsed)\n", val, elapsedTime)
	return duration, nil
}

func invocationPrefixCondition(i int, granularity int) string {
	if granularity < 1 {
		panic("granularity must be 1 (for 16^1) or more")
	}
	mask := (1 << (4 * granularity)) - 1
	if i != (i & mask) {
		panic("i must be less than 16^granularity")
	}

	// Reverse the bits in i (within mask)
	// to sample uniformly over the keyspace.
	// I.E. For granularity = 3, the samples would be:
	// i=0: 0x000 (0000 0000 0000)
	// i=1: 0x800 (1000 0000 0000)
	// i=2: 0x400 (0100 0000 0000)
	// i=3: 0x600 (1100 0000 0000)
	//
	// Rather than 0x000, 0x001, 0x002, 0x003...
	x := bits.RotateLeft(bits.Reverse(uint(i)), 4*granularity)

	// Generate a format to print a number as a given number of hexadecimal digits.
	format := fmt.Sprintf("%%0%vx", granularity)
	// Use that format to print the number as hexadecimal.
	hexPrefix := fmt.Sprintf(format, x)

	return fmt.Sprintf("STARTS_WITH(InvocationId, '%s')", hexPrefix)
}

// Generates a condition like 'STARTS_WITH(InvocationId, '000') OR STARTS_WITH(InvocationId, '800') OR ...'
// to select rows with a number of invocation ID prefixes.
func invocationPrefixesCondition(i int, granularity int, prefixCount int) string {
	var queryBuilder strings.Builder
	for j := 0; j < prefixCount; j++ {
		if j > 0 {
			queryBuilder.WriteString(" OR ")
		}
		offset := i*prefixCount + j
		queryBuilder.WriteString(invocationPrefixCondition(offset, granularity))
	}
	return queryBuilder.String()
}
