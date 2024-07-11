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

package artifacts

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strconv"
	"text/template"
	"time"

	"cloud.google.com/go/bigquery"
	"google.golang.org/api/iterator"

	"go.chromium.org/luci/common/errors"

	"go.chromium.org/luci/resultdb/bqutil"
	"go.chromium.org/luci/resultdb/internal/pagination"
	pb "go.chromium.org/luci/resultdb/proto/v1"
)

type BQClient interface {
	ReadTestArtifactGroups(ctx context.Context, opts ReadTestArtifactGroupsOpts) (groups []*TestArtifactGroups, nextPageToken string, err error)
}

// NewClient creates a new client for reading text_artifacts table.
func NewClient(ctx context.Context, gcpProject string) (*Client, error) {
	client, err := bqutil.Client(ctx, gcpProject)
	if err != nil {
		return nil, err
	}
	return &Client{client: client}, nil
}

// Client to read ResultDB text_artifacts.
type Client struct {
	client *bigquery.Client
}

// Close releases any resources held by the client.
func (c *Client) Close() error {
	return c.client.Close()
}

// TestArtifactGroups represents matching artifacts in each (test id, variant hash, artifact id) group.
type TestArtifactGroups struct {
	TestID      string
	Variant     bigquery.NullJSON
	VariantHash string
	ArtifactID  string
	// At most 3 matching artifacts are included here.
	// MatchingArtifacts are sorted in partition_time DESC, invocation_id, result_id order.
	Artifacts     []*MatchingArtifact
	MatchingCount int32
	// Maximum partition_time of artifacts in this group.
	MaxPartitionTime time.Time
}

type MatchingArtifact struct {
	InvocationID string
	ResultID     string
	// The creation time of the parent invocation.
	PartitionTime time.Time
	// Test status associated with this artifact.
	TestStatus bigquery.NullString
	// Artifact content that matches the search.
	Match string
	// Artifact content that is immediately before the match. At most one line above.
	MatchWithContextBefore string
	// Artifact content that is immediately after the match. At most one line below.
	MatchWithContextAfter string
}

func parseReadTestArtifactGroupsPageToken(pageToken string) (afterMaxPartitionTimeUnix int, afterTestID, afterVariantHash, afterArtifactID string, err error) {
	tokens, err := pagination.ParseToken(pageToken)
	if err != nil {
		return 0, "", "", "", err
	}

	if len(tokens) != 4 {
		return 0, "", "", "", pagination.InvalidToken(errors.Reason("expected 4 components, got %d", len(tokens)).Err())
	}

	afterMaxPartitionTimeUnix, err = strconv.Atoi(tokens[0])
	if err != nil {
		return 0, "", "", "", pagination.InvalidToken(errors.Reason("expect the first page_token component to be an integer").Err())
	}
	return afterMaxPartitionTimeUnix, tokens[1], tokens[2], tokens[3], nil
}

var readTestArtifactGroupTmpl = template.Must(template.New("").Parse(`
	SELECT test_id as TestID,
			ANY_VALUE(test_variant) as Variant,
			test_variant_hash as VariantHash,
			artifact_id as ArtifactID,
			COUNT(*) as MatchingCount,
			max(partition_time) as MaxPartitionTime,
			ARRAY_AGG(STRUCT(
					invocation_id as InvocationID,
					result_id as ResultID,
					partition_time as PartitionTime,
					test_status as TestStatus,
					REGEXP_EXTRACT(content, @searchRegex) AS Match,
					REGEXP_EXTRACT(content, @searchContextBeforeRegex) AS MatchWithContextBefore,
					REGEXP_EXTRACT(content, @searchContextAfterRegex) AS MatchWithContextAfter)
				ORDER BY partition_time DESC, invocation_id, result_id LIMIT 3) as Artifacts,
		FROM text_artifacts
		WHERE project = @project
		AND REGEXP_CONTAINS(content, @searchRegex)
		-- STARTS_WITH empty string matches all test_ids.
		AND STARTS_WITH(test_id, @testIDPrefix)
		AND STARTS_WITH(artifact_id, @artifactIDPrefix)
		-- Start time is exclusive.
		AND partition_time > @startTime
		-- End time is inclusive.
		AND partition_time <= @endTime
		-- Exclude invocation level artifact.
		AND test_id != ""
		-- Exclude rows with no test_variant_hash (this field is added recently, rows ingested before doesn't have this field set).
		AND test_variant_hash != ""
		-- Only return artifacts which caller has permission to access.
		AND realm in UNNEST(@subRealms)
		GROUP BY test_id, test_variant_hash, artifact_id
		{{if .pagination}}
			HAVING
				UNIX_SECONDS(MaxPartitionTime) < @afterMaxPartitionTimeUnix
				OR (UNIX_SECONDS(MaxPartitionTime) = @afterMaxPartitionTimeUnix AND TestID > @afterTestID)
				OR (UNIX_SECONDS(MaxPartitionTime) = @afterMaxPartitionTimeUnix AND TestID = @afterTestID AND VariantHash > @afterVariantHash)
				OR (UNIX_SECONDS(MaxPartitionTime) = @afterMaxPartitionTimeUnix AND TestID = @afterTestID AND VariantHash = @afterVariantHash AND  ArtifactID > @afterArtifactID)
		{{end}}
		ORDER BY MaxPartitionTime DESC , TestID, VariantHash, ArtifactID
		LIMIT @limit
	`))

func generateReadTestArtifactGroupsQuery(opts ReadTestArtifactGroupsOpts) (string, error) {
	var b bytes.Buffer
	err := readTestArtifactGroupTmpl.ExecuteTemplate(&b, "", map[string]any{
		"pagination": opts.PageToken != "",
	})
	if err != nil {
		return "", errors.Annotate(err, "execute template").Err()
	}
	return b.String(), nil
}

type ReadTestArtifactGroupsOpts struct {
	Project          string
	SearchString     *pb.ArtifactContentMatcher
	TestIDPrefix     string
	ArtifactIDPrefix string
	StartTime        time.Time
	EndTime          time.Time
	SubRealms        []string
	Limit            int
	PageToken        string
}

func (c *Client) ReadTestArtifactGroups(ctx context.Context, opts ReadTestArtifactGroupsOpts) (groups []*TestArtifactGroups, nextPageToken string, err error) {
	var afterMaxPartitionTimeUnix int
	var afterTestID, afterVariantHash, afterArtifactID string
	if opts.PageToken != "" {
		afterMaxPartitionTimeUnix, afterTestID, afterVariantHash, afterArtifactID, err = parseReadTestArtifactGroupsPageToken(opts.PageToken)
		if err != nil {
			return nil, "", err
		}
	}
	query, err := generateReadTestArtifactGroupsQuery(opts)
	if err != nil {
		return nil, "", err
	}
	q := c.client.Query(query)
	q.DefaultDatasetID = "internal"
	q.Parameters = []bigquery.QueryParameter{
		{Name: "project", Value: opts.Project},
		{Name: "testIDPrefix", Value: opts.TestIDPrefix},
		{Name: "artifactIDPrefix", Value: opts.ArtifactIDPrefix},
		{Name: "searchRegex", Value: regexPattern(opts.SearchString)},
		{Name: "searchContextBeforeRegex", Value: fmt.Sprintf("(?:\\r\\n|\\r|\\n)?(.*(?:\\r\\n|\\r|\\n)?.*)%s", regexPattern(opts.SearchString))},
		{Name: "searchContextAfterRegex", Value: fmt.Sprintf("%s(.*(?:\\r\\n|\\r|\\n)?.*)(?:\\r\\n|\\r|\\n)?", regexPattern(opts.SearchString))},
		{Name: "startTime", Value: opts.StartTime},
		{Name: "endTime", Value: opts.EndTime},
		{Name: "subRealms", Value: opts.SubRealms},
		{Name: "limit", Value: opts.Limit},
		{Name: "afterMaxPartitionTimeUnix", Value: afterMaxPartitionTimeUnix},
		{Name: "afterTestID", Value: afterTestID},
		{Name: "afterVariantHash", Value: afterVariantHash},
		{Name: "afterArtifactID", Value: afterArtifactID},
	}

	it, err := q.Read(ctx)
	if err != nil {
		return nil, "", errors.Annotate(err, "running query").Err()
	}
	results := []*TestArtifactGroups{}
	for {
		row := &TestArtifactGroups{}
		err := it.Next(row)
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return nil, "", errors.Annotate(err, "obtain next test artifact groups row").Err()
		}
		results = append(results, row)
	}
	if opts.Limit != 0 && len(results) == int(opts.Limit) {
		lastGroup := results[len(results)-1]
		nextPageToken = pagination.Token(fmt.Sprint(lastGroup.MaxPartitionTime.Unix()), lastGroup.TestID, lastGroup.VariantHash, lastGroup.ArtifactID)
	}
	return results, nextPageToken, nil
}

func regexPattern(matcher *pb.ArtifactContentMatcher) string {
	switch m := matcher.Matcher.(type) {
	case *pb.ArtifactContentMatcher_ExactContain:
		return regexp.QuoteMeta(m.ExactContain)
	case *pb.ArtifactContentMatcher_RegexContain:
		return m.RegexContain
	default:
		panic("No matching operations")
	}
}
