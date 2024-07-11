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
	"strings"
	"text/template"
	"time"

	"cloud.google.com/go/bigquery"
	"google.golang.org/api/iterator"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/resultdb/bqutil"
	"go.chromium.org/luci/resultdb/internal/pagination"
	pb "go.chromium.org/luci/resultdb/proto/v1"
)

const MAX_MATCH_LENGTH = 1e4 // 10kb.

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

type TestArtifactGroups struct {
	TestID           string
	Variant          bigquery.NullJSON
	VariantHash      string
	ArtifactID       string
	Artifacts        []*MatchingArtifact
	MatchingCount    int32
	MaxPartitionTime time.Time
}

type MatchingArtifact struct {
	InvocationID           string
	ResultID               string
	PartitionTime          time.Time
	TestStatus             string
	Match                  string
	MatchWithContextBefore string
	MatchWithContextAfter  string
}

func parseReadTestArtifactGroupsPageToken(pageToken string) (afterMaxPartitionTimeUnix, afterTestID, afterVariantHash, afterArtifactID string, err error) {
	tokens, err := pagination.ParseToken(pageToken)
	if err != nil {
		return "", "", "", "", err
	}

	if len(tokens) != 4 {
		return "", "", "", "", pagination.InvalidToken(errors.Reason("expected 4 components, got %d", len(tokens)).Err())
	}

	return tokens[0], tokens[1], tokens[2], tokens[3], nil
}

var readTestArtifactGroupTmpl = template.Must(template.New("").Parse(`
	SELECT atf.test_id as TestID,
			ANY_VALUE(atf.test_variant) as Variant,
			atf.test_variant_hash as VariantHash,
			atf.artifact_id as ArtifactID,
			COUNT(*) as MatchingCount,
			max(partition_time) as MaxPartitionTime,
			ARRAY_AGG(STRUCT(
					invocation_id as InvocationID,
					atf.result_id as ResultID,
					atf.partition_time as PartitionTime,
					atf.test_status as TestStatus,
					SUBSTR(REGEXP_EXTRACT(content, @searchRegex),1, @maxMatchLength) AS Match,
					REGEXP_EXTRACT(content, @searchContextBeforeRegex) AS MatchWithContextBefore,
					REGEXP_EXTRACT(content, @searchContextAfterRegex) AS MatchWithContextAfter)
				ORDER BY atf.partition_time DESC LIMIT 3) as Artifacts,
		FROM luci-resultdb.internal.text_artifacts atf
		WHERE atf.project = @project
		AND REGEXP_CONTAINS(atf.content, @searchRegex)
		-- STARTS_WITH empty string matches all test_ids.
		AND STARTS_WITH(atf.test_id, @testIDPrefix)
		AND STARTS_WITH(atf.artifact_id, @artifactIDPrefix)
		-- Start time is exclusive.
		AND atf.partition_time > @startTime
		-- End time is inclusive.
		AND atf.partition_time <= @endTime
		-- Exclude invocation level artifact.
		AND atf.test_id != ""
		-- Exclude rows with no test_variant_hash (this field is added recently, rows ingested before doesn't have this field set).
		AND atf.test_variant_hash != ""
		-- Only return artifacts which caller has permission to access.
		--AND atf.realm in UNNEST(@subRealms)
		GROUP BY atf.test_id, atf.test_variant_hash, atf.artifact_id
		ORDER BY MaxPartitionTime DESC , TestID, VariantHash, ArtifactID
		{{if .pagination}}
			HAVING
				UNIX_SECONDS(MaxPartitionTime) < @afterMaxPartitionTimeUnix
				OR (UNIX_SECONDS(MaxPartitionTime) = @afterMaxPartitionTime AND TestID > @afterTestID)
				OR (UNIX_SECONDS(MaxPartitionTime) = @afterMaxPartitionTime AND TestID = @afterTestID AND VariantHash > @afterVariantHash)
				OR (UNIX_SECONDS(MaxPartitionTime) = @afterMaxPartitionTime AND TestID = @afterTestID AND VariantHash = @afterVariantHash AND  ArtifactID = @afterArtifactID)
		{{end}}
		LIMIT @limit
	`))

func generateReadTestArtifactGroupsQuery(opts ReadTestArtifactGroupsOpts) (string, error) {
	var b bytes.Buffer
	err := readTestArtifactGroupTmpl.ExecuteTemplate(&b, "", map[string]any{
		"Pagination": opts.PageToken != "",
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
	var afterMaxPartitionTimeUnix, afterTestID, afterVariantHash, afterArtifactID string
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
		{Name: "maxMatchLength", Value: int64(MAX_MATCH_LENGTH)},
		{Name: "subRealms", Value: opts.SubRealms},
		{Name: "limit", Value: opts.Limit},
		{Name: "afterMaxPartitionTimeUnix", Value: afterMaxPartitionTimeUnix},
		{Name: "afterTestID", Value: afterTestID},
		{Name: "afterVariantHash", Value: afterVariantHash},
		{Name: "afterArtifactID", Value: afterArtifactID},
	}

	// TODO remove when submission.
	printQueryWithParameters(ctx, query, q.Parameters)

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
		nextPageToken = pagination.Token(string(lastGroup.MaxPartitionTime.Unix()), lastGroup.TestID, lastGroup.VariantHash, lastGroup.ArtifactID)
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

// TODO remove when submission.
func printQueryWithParameters(ctx context.Context, query string, param []bigquery.QueryParameter) {
	for _, p := range param {
		query = strings.ReplaceAll(query, "@"+p.Name, fmt.Sprintf("\"%v\"", p.Value))
	}
	logging.Infof(ctx, query)
}
