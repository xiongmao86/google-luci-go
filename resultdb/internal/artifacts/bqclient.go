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
	ReadTestArtifactGroups(ctx context.Context, opts ReadTestArtifactGroupsOpts) (groups []*TestArtifactGroup, nextPageToken string, err error)
	ReadTestArtifacts(ctx context.Context, opts ReadTestArtifactsOpts) (rows []*MatchingArtifact, nextPageToken string, err error)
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

// TestArtifactGroup represents matching artifacts in each (test id, variant hash, artifact id) group.
type TestArtifactGroup struct {
	TestID      string
	Variant     bigquery.NullJSON
	VariantHash string
	ArtifactID  string
	// At most 3 matching artifacts are included here.
	// MatchingArtifacts are sorted in partition_time DESC, invocation_id, result_id order.
	Artifacts []*MatchingArtifact
	// Total number of matching artifacts.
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

var maxMatchSize = 10 * 1024 // 10kib.

// TODO (beining@): This query only searches from the first 10 MB of each artifacts.
// Big artifacts which have being splitted across multiple rows (as we have a limit of 10MB for a BQ row), only the first row will be included in the search.
// We need to consider three scenarios if we want search across all shards
// - The match content may split to multiple shards
// - The match content is fully in a shard, but a context being split in another shard
// - Multiple match content in different shards
var readTestArtifactGroupTmpl = template.Must(template.New("").Parse(`
	WITH dedup AS (
		SELECT
			invocation_id,
			test_id,
			result_id,
			artifact_id,
			ANY_VALUE(test_variant) as test_variant,
			ANY_VALUE(test_variant_hash) as test_variant_hash,
			ANY_VALUE(content) as content,
			ANY_VALUE(test_status) as test_status,
			ANY_VALUE(partition_time) as partition_time,
  	FROM internal.text_artifacts
		WHERE project = @project
			-- Only include the first shard for each artifact.
			AND shard_id = 0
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
		GROUP BY project, test_id, artifact_id, invocation_id, result_id, shard_id
	)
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
					SUBSTR(REGEXP_EXTRACT(content, @searchRegex), 0, @maxMatchSize) AS Match,
					-- Truncate from the front for context before the match. This is done by reversing the returned string, truncate from the back and reverse the string back.
					REVERSE(SUBSTR(REVERSE(REGEXP_EXTRACT(content, @searchContextBeforeRegex)), 0, @maxMatchSize)) AS MatchWithContextBefore,
					SUBSTR(REGEXP_EXTRACT(content, @searchContextAfterRegex), 0, @maxMatchSize) AS MatchWithContextAfter)
				ORDER BY partition_time DESC, invocation_id, result_id LIMIT 3) as Artifacts,
		FROM dedup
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

func (c *Client) ReadTestArtifactGroups(ctx context.Context, opts ReadTestArtifactGroupsOpts) (groups []*TestArtifactGroup, nextPageToken string, err error) {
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
	lineEndingRegex := "(?:\\r\\n|\\r|\\n)"
	searchRegex := regexPattern(opts.SearchString)
	// The three regex below should be the same with capture groups at different position to capture the match, context before the match, context after the match.
	searchContextBeforeRegex := fmt.Sprintf("%s?(.*%s?.*)%s.*%s?.*%s?", lineEndingRegex, lineEndingRegex, searchRegex, lineEndingRegex, lineEndingRegex)
	searchContextAfterRegex := fmt.Sprintf("%s?.*%s?.*%s(.*%s?.*)%s?", lineEndingRegex, lineEndingRegex, searchRegex, lineEndingRegex, lineEndingRegex)
	fullSearchRegex := fmt.Sprintf("%s?.*%s?.*(%s).*%s?.*%s?", lineEndingRegex, lineEndingRegex, searchRegex, lineEndingRegex, lineEndingRegex)

	q := c.client.Query(query)
	q.DefaultDatasetID = "internal"
	q.Parameters = []bigquery.QueryParameter{
		{Name: "project", Value: opts.Project},
		{Name: "testIDPrefix", Value: opts.TestIDPrefix},
		{Name: "artifactIDPrefix", Value: opts.ArtifactIDPrefix},
		{Name: "searchRegex", Value: fullSearchRegex},
		{Name: "searchContextBeforeRegex", Value: searchContextBeforeRegex},
		{Name: "searchContextAfterRegex", Value: searchContextAfterRegex},
		{Name: "maxMatchSize", Value: maxMatchSize},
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
	results := []*TestArtifactGroup{}
	for {
		row := &TestArtifactGroup{}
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

var readTestArtifactsTmpl = template.Must(template.New("").Parse(`
	SELECT
		invocation_id as InvocationID,
		result_id as ResultID,
		ANY_VALUE(partition_time) as PartitionTime,
		ANY_VALUE(test_status) as TestStatus,
		REGEXP_EXTRACT(ANY_VALUE(content), @searchRegex) AS Match,
		REGEXP_EXTRACT(ANY_VALUE(content), @searchContextBeforeRegex) AS MatchWithContextBefore,
		REGEXP_EXTRACT(ANY_VALUE(content), @searchContextAfterRegex) AS MatchWithContextAfter
	FROM text_artifacts
	WHERE project = @project
		AND test_id = @testID
		AND artifact_id = @artifactID
		AND test_variant_hash = @testVariantHash
		-- Only include the first shard for each artifact.
		AND shard_id = 0
		AND REGEXP_CONTAINS(content, @searchRegex)
		-- Start time is exclusive.
		AND partition_time > @startTime
		-- End time is inclusive.
		AND partition_time <= @endTime
		-- Only return artifacts which caller has permission to access.
		AND realm in UNNEST(@subRealms)
	{{if .pagination}}
		AND (
			UNIX_SECONDS(partition_time) < @afterPartitionTimeUnix
			OR (UNIX_SECONDS(partition_time) < @afterPartitionTimeUnix AND invocation_id > @afterInvocationID)
			OR (UNIX_SECONDS(partition_time) < @afterPartitionTimeUnix AND invocation_id = @afterInvocationID AND result_id > @afterResultID)
		)
	{{end}}
	-- deduplicate rows.
	GROUP BY project, test_id, artifact_id, invocation_id, result_id, shard_id
	ORDER BY partition_time DESC, invocation_id, result_id
	LIMIT @limit
`))

func generateReadTestArtifactsQuery(opts ReadTestArtifactsOpts) (string, error) {
	var b bytes.Buffer
	err := readTestArtifactsTmpl.ExecuteTemplate(&b, "", map[string]any{
		"pagination": opts.PageToken != "",
	})
	if err != nil {
		return "", errors.Annotate(err, "execute template").Err()
	}
	return b.String(), nil
}

func parseReadTestArtifactsPageToken(pageToken string) (afterPartitionTime int, afterInvocationID, afterResultID string, err error) {
	tokens, err := pagination.ParseToken(pageToken)
	if err != nil {
		return 0, "", "", err
	}

	if len(tokens) != 3 {
		return 0, "", "", pagination.InvalidToken(errors.Reason("expected 3 components, got %d", len(tokens)).Err())
	}

	afterPartitionTime, err = strconv.Atoi(tokens[0])
	if err != nil {
		return 0, "", "", pagination.InvalidToken(errors.Reason("expect the first page_token component to be an integer").Err())
	}
	return afterPartitionTime, tokens[1], tokens[2], nil
}

type ReadTestArtifactsOpts struct {
	Project      string
	SearchString *pb.ArtifactContentMatcher
	TestID       string
	VariantHash  string
	ArtifactID   string
	StartTime    time.Time
	EndTime      time.Time
	SubRealms    []string
	Limit        int
	PageToken    string
}

func (c *Client) ReadTestArtifacts(ctx context.Context, opts ReadTestArtifactsOpts) (rows []*MatchingArtifact, nextPageToken string, err error) {
	var afterPartitionTimeUnix int
	var afterInvocationID, afterResultID string
	if opts.PageToken != "" {
		afterPartitionTimeUnix, afterInvocationID, afterResultID, err = parseReadTestArtifactsPageToken(opts.PageToken)
		if err != nil {
			return nil, "", nil
		}
	}
	query, err := generateReadTestArtifactsQuery(opts)
	if err != nil {
		return nil, "", err
	}
	q := c.client.Query(query)
	q.DefaultDatasetID = "internal"
	q.Parameters = []bigquery.QueryParameter{
		{Name: "project", Value: opts.Project},
		{Name: "testID", Value: opts.TestID},
		{Name: "artifactID", Value: opts.ArtifactID},
		{Name: "testVariantHash", Value: opts.VariantHash},
		{Name: "searchRegex", Value: regexPattern(opts.SearchString)},
		{Name: "searchContextBeforeRegex", Value: fmt.Sprintf("(?:\\r\\n|\\r|\\n)?(.*(?:\\r\\n|\\r|\\n)?.*)%s", regexPattern(opts.SearchString))},
		{Name: "searchContextAfterRegex", Value: fmt.Sprintf("%s(.*(?:\\r\\n|\\r|\\n)?.*)(?:\\r\\n|\\r|\\n)?", regexPattern(opts.SearchString))},
		{Name: "startTime", Value: opts.StartTime},
		{Name: "endTime", Value: opts.EndTime},
		{Name: "subRealms", Value: opts.SubRealms},
		{Name: "limit", Value: opts.Limit},
		{Name: "afterPartitionTimeUnix", Value: afterPartitionTimeUnix},
		{Name: "afterInvocationID", Value: afterInvocationID},
		{Name: "afterResultID", Value: afterResultID},
	}
	it, err := q.Read(ctx)
	if err != nil {
		return nil, "", errors.Annotate(err, "running query").Err()
	}
	results := []*MatchingArtifact{}
	for {
		row := &MatchingArtifact{}
		err := it.Next(row)
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return nil, "", errors.Annotate(err, "obtain next test matching artifact row").Err()
		}
		results = append(results, row)
	}
	if opts.Limit != 0 && len(results) == int(opts.Limit) {
		last := results[len(results)-1]
		nextPageToken = pagination.Token(fmt.Sprint(last.PartitionTime.Unix()), last.InvocationID, last.ResultID)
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
