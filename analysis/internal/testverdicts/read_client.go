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

package testverdicts

import (
	"context"
	"time"

	"cloud.google.com/go/bigquery"
	"google.golang.org/api/iterator"

	"go.chromium.org/luci/common/errors"

	"go.chromium.org/luci/analysis/internal/bqutil"
)

// NewReadClient creates a new client for reading test verdicts.
func NewReadClient(ctx context.Context, gcpProject string) (*ReadClient, error) {
	client, err := bqutil.Client(ctx, gcpProject)
	if err != nil {
		return nil, err
	}
	return &ReadClient{client: client}, nil
}

// ReadClient represents a client to read test verdicts from BigQuery.
type ReadClient struct {
	client *bigquery.Client
}

// Close releases any resources held by the client.
func (c *ReadClient) Close() error {
	return c.client.Close()
}

type ReadTestVerdictsPerSourcePositionOptions struct {
	Project     string
	TestID      string
	VariantHash string
	RefHash     string
	// Only test verdicts with allowed invocation realms can be returned.
	AllowedRealms []string
	// All returned commits has source position greater than PositionMustGreater.
	PositionMustGreater int64
	// The maximum number of commits to return.
	NumCommits int64
}

// CommitWithVerdicts represents a commit with test verdicts.
type CommitWithVerdicts struct {
	// Source position of this commit.
	Position int64
	// Commit hash of this commit.
	CommitHash string
	// Represent a branch in the source control.
	Ref *Ref
	// Realm of test verdicts at this commit.
	Realm string
	// Returns at most 20 test verdicts at this commit.
	TestVerdicts []*TestVerdict
}

type TestVerdict struct {
	TestID                string
	VariantHash           string
	RefHash               string
	InvocationID          string
	Status                string
	PartitionTime         time.Time
	PassedAvgDurationUsec bigquery.NullFloat64
	// COALESCE doesn't work for changelists struct due to discrepancy in the struct definition,
	// so we return both changelists and figure out which one to use in go code.
	HighLatencyChangelists []*Changelist
	LowLatencyChangelists  []*Changelist
	// Whether the caller has access to this test verdict.
	HasAccess bool
}

type Ref struct {
	Gitiles *Gitiles
}
type Gitiles struct {
	Host    bigquery.NullString
	Project bigquery.NullString
	Ref     bigquery.NullString
}

type Changelist struct {
	Host      bigquery.NullString
	Change    bigquery.NullInt64
	Patchset  bigquery.NullInt64
	OwnerKind bigquery.NullString
}

// ReadTestVerdictsPerSourcePosition returns commits with test verdicts in source position ascending order.
// Only return commits within the last 90 days.
func (c *ReadClient) ReadTestVerdictsPerSourcePosition(ctx context.Context, options ReadTestVerdictsPerSourcePositionOptions) ([]*CommitWithVerdicts, error) {
	query := `
	WITH
		test_verdicts_precompute AS (
			SELECT
				invocation.id AS invocation_id,
				-- All of these should be the same for all test results in a verdict.
				ANY_VALUE(invocation.realm) AS realm,
				ANY_VALUE(sources) AS sources,
				ANY_VALUE(source_ref) AS source_ref,
				ANY_VALUE(partition_time) as partition_time,
				-- For computing the test verdict.
				COUNTIF(expected) AS expected_count,
				COUNTIF(NOT COALESCE(expected, FALSE)) AS unexpected_count,
				COUNTIF(status = "SKIP") AS skipped_count,
				COUNT(*) AS total_count,
				AVG(IF(status = "PASS",duration_secs, NULL)) AS avg_passed_duration_sec,
			FROM test_results
			WHERE
				project = @project
				AND test_id = @testID
				AND variant_hash = @variantHash
				AND source_ref_hash = @refHash
				AND sources.gitiles_commit.position > @positionMustGreater
				-- Only 3 days of data required from the test_results table.
				-- The rest of the data should be in the test_verdicts already.
				AND partition_time > TIMESTAMP_SUB(CURRENT_TIMESTAMP(), INTERVAL 3 day)
			GROUP BY invocation.id
			-- We can sort and limit here to reduce the number of rows to join later on.
			ORDER BY sources.gitiles_commit.position desc
			LIMIT @limit
		),
		-- Low latency verdicts are computed from test_results table.
		low_latency_test_verdicts AS (
			SELECT
				*,
				-- We don't know the exoneration information.
				-- Possible verdicts are EXPECTED, UNEXPECTEDLY_SKIPPED, UNEXPECTED and FLAKY.
				CASE
					WHEN expected_count = total_count THEN 'EXPECTED'
					WHEN unexpected_count = skipped_count AND skipped_count = total_count THEN 'UNEXPECTEDLY_SKIPPED'
					WHEN unexpected_count = total_count THEN 'UNEXPECTED'
					ELSE 'FLAKY'
				END AS status,
			FROM test_verdicts_precompute
		),
		high_latency_test_verdicts AS (
			SELECT *,
				(SELECT AVG(IF(r.status = "PASS",r.duration , NULL)) FROM UNNEST(results) as r) as avg_passed_duration_sec
			FROM test_verdicts tv
			WHERE
				tv.project = @project
				AND tv.test_id = @testID
				AND tv.variant_hash =  @variantHash
				AND tv.source_ref_hash = @refHash
				AND tv.sources.gitiles_commit.position > @positionMustGreater
				AND tv.partition_time > TIMESTAMP_SUB(CURRENT_TIMESTAMP(), INTERVAL 90 day)
				-- We can sort and limit here to reduce the number of rows to join later on.
				ORDER BY sources.gitiles_commit.position desc
				LIMIT @limit
		),
		joined_verdicts AS (
			SELECT
				COALESCE(hltv.invocation.id, lltv.invocation_id) AS invocation_id,
				-- Prefer the high latency verdict if it exists, because high latency verdicts are computed with exoneration information,
				-- where low high verdicts are computed in the absence of exoneration information.
				COALESCE(hltv.status, lltv.status) AS status,
				COALESCE(hltv.sources.gitiles_commit.position, lltv.sources.gitiles_commit.position) AS source_position,
				COALESCE(hltv.sources.gitiles_commit.commit_hash, lltv.sources.gitiles_commit.commit_hash) AS commit_hash,
				COALESCE(hltv.invocation.realm, lltv.realm) AS realm,
				COALESCE(hltv.partition_time, lltv.partition_time) AS partition_time,
				COALESCE(hltv.avg_passed_duration_sec, lltv.avg_passed_duration_sec) AS avg_passed_duration_sec,
				hltv.sources AS low_latency_sources,
				lltv.sources AS high_latency_sources,
				COALESCE(hltv.source_ref, lltv.source_ref) AS source_ref,
			FROM high_latency_test_verdicts hltv
			-- Use a full outer join to capture all test verdicts in these two tables.
			FULL OUTER JOIN low_latency_test_verdicts lltv
			  -- Only need to join on invocation_id because both tables are been filtered by test variant branch.
				ON lltv.invocation_id = hltv.invocation.id
		)
	SELECT
		source_position AS Position,
		ANY_VALUE(commit_hash) AS CommitHash,
		ANY_VALUE(source_ref) AS Ref,
		ANY_VALUE(realm) AS Realm,
		ARRAY_AGG(STRUCT(
									@testID as TestID,
									@variantHash as VariantHash,
									@refHash as RefHash,
									invocation_id AS InvocationID,
									status AS Status,
									avg_passed_duration_sec AS PassedAvgDurationUsec,
									(SELECT ARRAY_AGG(STRUCT(host AS Host, change AS Change, patchset AS Patchset, owner_kind as OwnerKind)) FROM UNNEST(high_latency_sources.changelists)) AS HighLatencyChangelists,
									(SELECT ARRAY_AGG(STRUCT(host AS Host, change AS Change, patchset AS Patchset, owner_kind AS OwnerKind)) FROM UNNEST(low_latency_sources.changelists)) AS LowLatencyChangelists,
									realm IN UNNEST(@allowedRealms) as HasAccess)
							ORDER BY partition_time DESC LIMIT 20) AS TestVerdicts
	FROM joined_verdicts
	GROUP BY source_position
	ORDER BY source_position
	LIMIT @limit
	`
	q := c.client.Query(query)
	q.DefaultDatasetID = "internal"
	q.Parameters = []bigquery.QueryParameter{
		{Name: "project", Value: options.Project},
		{Name: "testID", Value: options.TestID},
		{Name: "variantHash", Value: options.VariantHash},
		{Name: "refHash", Value: options.RefHash},
		{Name: "positionMustGreater", Value: options.PositionMustGreater},
		{Name: "limit", Value: options.NumCommits},
		{Name: "allowedRealms", Value: options.AllowedRealms},
	}
	job, err := q.Run(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "running query").Err()
	}
	it, err := job.Read(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "read").Err()
	}
	results := []*CommitWithVerdicts{}
	for {
		row := &CommitWithVerdicts{}
		err := it.Next(row)
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return nil, errors.Annotate(err, "obtain next commit with test verdicts row").Err()
		}
		results = append(results, row)
	}
	return results, nil
}
