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

package loganalysis

import (
	"context"
	"fmt"

	"cloud.google.com/go/bigquery"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/resultdb/internal/tracing"
	"go.chromium.org/luci/resultdb/util/bqutil"
	"go.opentelemetry.io/otel/attribute"
	"google.golang.org/api/iterator"
)

func (c *Client) QueryArtifactPassingHashes(ctx context.Context, project, testID, artifactID string) (hashes map[int64]struct{}, err error) {
	ctx, s := tracing.Start(ctx, "go.chromium.org/luci/analysis/internal/analysis.ReadClusterHistory",
		attribute.String("project", project),
	)
	defer func() { tracing.End(s, err, attribute.Int("outcome", len(hashes))) }()

	sql := `
	WITH
  ten AS (
  SELECT
    content
  FROM
    text_artifacts
  WHERE
    TIMESTAMP_TRUNC(partition_time, DAY) >= TIMESTAMP_SUB(CURRENT_TIMESTAMP(), INTERVAL 3 DAY)
    AND PROJECT = @project
    AND test_id = @test_id
    AND artifact_shard LIKE @artifact_shard
    AND test_status = 'PASS'
  LIMIT
    10)
SELECT
  DISTINCT FARM_FINGERPRINT(REGEXP_REPLACE(line, @regex, '')) hash
FROM
  UNNEST((
    SELECT
      SPLIT(STRING_AGG(content,'\n'), '\n') AS lines
    FROM
      ten)) line
	`
	q := c.client.Query(sql)
	q.DefaultDatasetID = bqutil.InternalDatasetID
	q.Parameters = append(q.Parameters,
		bigquery.QueryParameter{Name: "project", Value: project},
		bigquery.QueryParameter{Name: "test_id", Value: testID},
		bigquery.QueryParameter{Name: "artifact_shard", Value: fmt.Sprintf("%s:%%", artifactID)},
		bigquery.QueryParameter{Name: "regex", Value: CombinedRegexpString})
	job, err := q.Run(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "querying artifact passing hashes").Err()
	}
	it, err := job.Read(ctx)
	if err != nil {
		return nil, handleJobReadError(err)
	}
	hashes = map[int64]struct{}{}
	for {
		rowVals := map[string]bigquery.Value{}
		err := it.Next(&rowVals)
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, errors.Annotate(err, "obtain next hash").Err()
		}
		hashes[rowVals["hash"].(int64)] = struct{}{}
	}
	return hashes, nil
}
