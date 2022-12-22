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

package analysis

import (
	"context"
	"time"

	"cloud.google.com/go/bigquery"
	"google.golang.org/api/iterator"

	"go.chromium.org/luci/analysis/internal/bqutil"
	"go.chromium.org/luci/analysis/internal/clustering"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/trace"
)

type ReadClusterHistoryOptions struct {
	Project   string
	ClusterID clustering.ClusterID
	Days      int32
}

type ReadClusterHistoryDay struct {
	Date                       time.Time
	PresubmitRejects           int32
	CriticalFailuresExonerated int32
	Failures                   int32
	Realms                     []string
}

// ReadCluster reads information about a list of clusters.
// If the dataset for the LUCI project does not exist, returns ProjectNotExistsErr.
func (c *Client) ReadClusterHistory(ctx context.Context, options ReadClusterHistoryOptions) (ret []*ReadClusterHistoryDay, err error) {
	_, s := trace.StartSpan(ctx, "go.chromium.org/luci/analysis/internal/analysis/ReadClusters")
	s.Attribute("project", options.Project)
	defer func() { s.End(err) }()

	dataset, err := bqutil.DatasetForProject(options.Project)
	if err != nil {
		return nil, errors.Annotate(err, "getting dataset").Err()
	}

	// TODO(mwarton): check realms.

	// Works out to ~ 0.4 cents for 7 days as measured 2022-11-29
	q := c.client.Query(`
	with items as (SELECT
		cluster_algorithm,
		cluster_id,
		partition_time,
		test_run_id,
		realm,
		is_included_with_high_priority,
		COALESCE(ARRAY_LENGTH(exonerations) > 0, FALSE) as is_exonerated,
		build_status = 'FAILURE' as build_failed,
			-- Presubmit run and tryjob is critical, and
			(build_critical AND
			  -- Exonerated for a reason other than NOT_CRITICAL or UNEXPECTED_PASS.
			  -- Passes are not ingested by LUCI Analysis, but if a test has both an unexpected pass
			  -- and an unexpected failure, it will be exonerated for the unexpected pass.
			  (EXISTS
				(SELECT TRUE FROM UNNEST(exonerations) e
				-- TODO(b/250541091): Temporarily exclude OCCURS_ON_MAINLINE.
				WHERE e.Reason = 'OCCURS_ON_OTHER_CLS'))) as is_critical_and_exonerated,
		-- The identity of the first changelist that was tested, assuming the
			-- result was part of a presubmit run, and the owner of the presubmit
			-- run was a user and not automation.
			IF(ARRAY_LENGTH(changelists)>0 AND presubmit_run_owner='user',
				CONCAT(changelists[OFFSET(0)].host, changelists[OFFSET(0)].change),
				NULL) as presubmit_run_user_cl_id,
			(is_ingested_invocation_blocked AND build_critical AND
			  presubmit_run_mode = 'FULL_RUN') as is_presubmit_reject,
			changelists IS NULL OR ARRAY_LENGTH(changelists) = 0 AS is_postsubmit,
			is_test_run_blocked as is_test_run_fail,
	  FROM
		clustered_failures
	  WHERE
		cluster_algorithm = @clusterAlgorithm AND
		cluster_id = @clusterID AND
		partition_time > TIMESTAMP_TRUNC(TIMESTAMP_SUB(CURRENT_TIMESTAMP(), INTERVAL @days DAY), DAY)
	  )
	  SELECT
		timestamp(date(partition_time)) as Date,
		COUNT(DISTINCT IF(is_presubmit_reject AND is_included_with_high_priority AND NOT is_exonerated AND build_failed, presubmit_run_user_cl_id, NULL)) as PresubmitRejects,
		COUNTIF(is_included_with_high_priority) as Failures,
		COUNTIF(is_critical_and_exonerated AND is_included_with_high_priority) as CriticalFailuresExonerated,
		ARRAY_AGG(realm) as realms,
	  FROM items
	  group by 1
	  order by 1 ASC
	`)
	q.DefaultDatasetID = dataset
	q.Parameters = []bigquery.QueryParameter{
		{Name: "clusterAlgorithm", Value: options.ClusterID.Algorithm},
		{Name: "clusterID", Value: options.ClusterID.ID},
		{Name: "days", Value: options.Days - 1},
	}
	job, err := q.Run(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "querying cluster history").Err()
	}
	it, err := job.Read(ctx)
	if err != nil {
		return nil, handleJobReadError(err)
	}
	days := []*ReadClusterHistoryDay{}
	for {
		row := &ReadClusterHistoryDay{}
		err := it.Next(row)
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, errors.Annotate(err, "obtain next cluster history day row").Err()
		}
		days = append(days, row)
	}
	return days, nil
}
