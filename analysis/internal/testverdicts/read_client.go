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

package testverdicts

import (
	"context"
	"time"

	"cloud.google.com/go/bigquery"
	"google.golang.org/api/iterator"

	"go.chromium.org/luci/analysis/internal/bqutil"
	"go.chromium.org/luci/common/errors"
)

// NewClient creates a new client for reading changepints.
func NewReadClient(ctx context.Context, gcpProject string) (*ReadClient, error) {
	client, err := bqutil.Client(ctx, gcpProject)
	if err != nil {
		return nil, err
	}
	return &ReadClient{client: client}, nil
}

// Client to read LUCI Analysis changepoints.
type ReadClient struct {
	client *bigquery.Client
}

// Close releases any resources held by the client.
func (c *ReadClient) Close() error {
	return c.client.Close()
}

type ReadTestVerdictsPerCommitPositionOptions struct {
	Project            string
	TestID             string
	VariantHash        string
	RefHash            string
	AllowedRealms      []string
	PositionLowerBound int64 // exclusive
	NumCommits         int64
}

type CommitWithVerdicts struct {
	Position   int64
	CommitHash string
	// Point to a branch in the source control.
	Ref          *Ref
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
	Changelists           []*Changelist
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

// Return commits in ascending order.
func (c *ReadClient) ReadTestVerdictsPerCommitPosition(ctx context.Context, options *ReadTestVerdictsPerCommitPositionOptions) ([]*CommitWithVerdicts, error) {
	query := `
	SELECT
		sources.gitiles_commit.position as Position,
		ANY_VALUE(sources.gitiles_commit.commit_hash) as CommitHash,
		ANY_VALUE(source_ref) as Ref,
		ARRAY_AGG(STRUCT(test_id as TestID ,
									variant_hash as VariantHash,
									source_ref_hash as RefHash,
									invocation.id as InvocationID,
									status as Status,
									(SELECT AVG(IF(r.status = "PASS",r.duration , NULL)) FROM UNNEST(results) as r) as PassedAvgDurationUsec,
									(SELECT ARRAY_AGG(STRUCT(host as Host, change as Change, patchset as Patchset, owner_kind as OwnerKind)) FROM UNNEST(sources.changelists)) as Changelists,
									partition_time as PartitionTime) LIMIT 20) as TestVerdicts
	FROM internal.test_verdicts
	WHERE project = @project
		AND test_id = @testID
		AND variant_hash = @variantHash
		AND source_ref_hash = @refHash
		AND sources.gitiles_commit.position > @minCommitPosition
		AND invocation.realm IN UNNEST(@allowedRealms)
	GROUP BY sources.gitiles_commit.position
	ORDER BY sources.gitiles_commit.position
	LIMIT @limit
	`
	q := c.client.Query(query)
	q.DefaultDatasetID = "internal"
	q.Parameters = []bigquery.QueryParameter{
		{Name: "project", Value: options.Project},
		{Name: "testID", Value: options.TestID},
		{Name: "variantHash", Value: options.VariantHash},
		{Name: "refHash", Value: options.RefHash},
		{Name: "minCommitPosition", Value: options.PositionLowerBound},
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
			return nil, errors.Annotate(err, "obtain next test verdicts row").Err()
		}
		results = append(results, row)
	}
	return results, nil
}
