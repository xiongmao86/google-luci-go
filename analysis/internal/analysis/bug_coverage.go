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

package analysis

import (
	"context"
	"strings"

	"cloud.google.com/go/bigquery"
	"go.opentelemetry.io/otel/attribute"
	"google.golang.org/api/iterator"

	"go.chromium.org/luci/analysis/internal/aip"
	"go.chromium.org/luci/analysis/internal/bqutil"
	"go.chromium.org/luci/analysis/internal/tracing"
	pb "go.chromium.org/luci/analysis/proto/v1"
	"go.chromium.org/luci/common/errors"
)

type QueryBugCoverageOptions struct {
	Project       string
	FailureFilter *aip.Filter
	Days          int32
	Realms        []string
}

// ReadCluster reads information about a list of clusters.
// If the dataset for the LUCI project does not exist, returns ProjectNotExistsErr.
func (c *Client) QueryBugCoverage(ctx context.Context, options QueryBugCoverageOptions) (ret []*pb.TestBugCoverage, err error) {
	ctx, s := tracing.Start(ctx, "go.chromium.org/luci/analysis/internal/analysis.QueryBugCoverage",
		attribute.String("project", options.Project),
	)
	defer func() { tracing.End(s, err, attribute.Int("outcome", len(ret))) }()

	// Note that the content of the filter and order_by clause is untrusted
	// user input and is validated as part of the Where/OrderBy clause
	// generation here.
	// FIXME: we need a column prefix for the table qualification.
	const parameterPrefix = "w_"
	whereClause, parameters, err := ClusteredFailuresTable.WhereClause(options.FailureFilter, parameterPrefix)
	if err != nil {
		return nil, errors.Annotate(err, "failure_filter").Tag(InvalidArgumentTag).Err()
	}

	sql := `
	WITH
  failures AS (
  SELECT
    *  
  FROM
    ` + "`luci-analysis-dev.internal.clustered_failures`" + `
  WHERE
	partition_time >= TIMESTAMP_SUB(TIMESTAMP_TRUNC(CURRENT_TIMESTAMP(), DAY), INTERVAL @days DAY)
  AND project = @project
  AND cluster_algorithm like 'testname-%'
	AND (` + whereClause + `)
  )
	SELECT
  c1.cluster_id as id,
  c1.test_id,
  c2.cluster_algorithm as sub_algorithm,
  count(*) as number_total,
  if(c2.cluster_algorithm like 'testname-%', '', ANY_VALUE(c2.failure_reason.primary_error_message)) as example_failure_reason,
  if(c2.cluster_algorithm like 'testname-%', '', c2.cluster_id) as sub_id,
  if(c2.cluster_algorithm like 'testname-%', MAX(c1.bug_tracking_component.system), '') as bug_tracking_system,
  if(c2.cluster_algorithm like 'testname-%', MAX(c1.bug_tracking_component.component), '') as bug_tracking_component,
  countif(c1.presubmit_run_id is not null) as number_presubmit,
	countif(c1.is_included_with_high_priority) as number_unmapped,
FROM
  failures c1
  LEFT OUTER JOIN
  ` + "`luci-analysis-dev.internal.clustered_failures`" + ` c2
  ON c1.test_id = c2.test_id and c1.variant_hash = c2.variant_hash and c1.ingested_invocation_id = c2.ingested_invocation_id and c1.project = c2.project and c1.partition_time = c2.partition_time
WHERE
	c2.partition_time >= TIMESTAMP_SUB(TIMESTAMP_TRUNC(CURRENT_TIMESTAMP(), DAY), INTERVAL @days DAY)
  AND c2.project = @project
  AND (c2.cluster_algorithm like 'testname-%' OR c2.is_included_with_high_priority)
	AND c1.realm IN UNNEST(@realms)
GROUP BY
  1, 2,3,6
order by 1, 4 desc
LIMIT
  500
	`
	q := c.client.Query(sql)
	q.DefaultDatasetID = bqutil.InternalDatasetID
	q.Parameters = toBigQueryParameters(parameters)
	q.Parameters = append(q.Parameters,
		bigquery.QueryParameter{Name: "project", Value: options.Project},
		bigquery.QueryParameter{Name: "realms", Value: options.Realms},
		bigquery.QueryParameter{Name: "days", Value: options.Days})
	job, err := q.Run(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "querying bug coverage").Err()
	}
	it, err := job.Read(ctx)
	if err != nil {
		return nil, handleJobReadError(err)
	}
	tests := []*pb.TestBugCoverage{}
	test := &pb.TestBugCoverage{Clusters: []*pb.TestBugCoverageCluster{}}
	for {
		rowVals := map[string]bigquery.Value{}
		err := it.Next(&rowVals)
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, errors.Annotate(err, "obtain next bug coverage row").Err()
		}
		algorithm := rowVals["sub_algorithm"].(string)
		if strings.HasPrefix(algorithm, "testname-") {
			// This is a new test.
			if test.TestId != "" {
				tests = append(tests, test)
				test = &pb.TestBugCoverage{Clusters: []*pb.TestBugCoverageCluster{}}
			}
			test.TestId = rowVals["test_id"].(string)
			test.TotalFailures = rowVals["number_total"].(int64)
			test.PresubmitFailures = rowVals["number_presubmit"].(int64)
			test.UnassociatedFailures = rowVals["number_unmapped"].(int64)
			if rowVals["bug_tracking_system"] != nil {
				test.BugTrackingSystem = rowVals["bug_tracking_system"].(string)
			}
			if rowVals["bug_component"] != nil {
				test.BugComponent = rowVals["bug_component"].(string)
			}
		} else {
			// This is a cluster in the previous test.
			cluster := &pb.TestBugCoverageCluster{}
			cluster.ClusterAlgorithm = algorithm
			cluster.ClusterId = rowVals["sub_id"].(string)
			if rowVals["example_failure_reason"] != nil {
				cluster.ExampleFailureReason = rowVals["example_failure_reason"].(string)
			}
			cluster.TotalFailures = rowVals["number_total"].(int64)
			cluster.PresubmitFailures = rowVals["number_presubmit"].(int64)
			test.Clusters = append(test.Clusters, cluster)
		}
	}
	if test.TestId != "" {
		tests = append(tests, test)
	}
	return tests, nil
}
