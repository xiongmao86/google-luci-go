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

// Package testmetadata implements methods to query from TestMetadata spanner table.
package testmetadata

import (
	"context"
	"text/template"
	"time"

	"google.golang.org/protobuf/proto"

	"cloud.google.com/go/spanner"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/resultdb/internal/pagination"
	"go.chromium.org/luci/resultdb/internal/spanutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
)

// TestMetadataRow represents a row in the TestMetadata table.
type TestMetadataRow struct {
	Project      string
	TestID       string
	RefHash      []byte
	SubRealm     string
	LastUpdated  time.Time
	TestMetadata *pb.TestMetadata
	SourceRef    *pb.SourceRef
	Position     uint64
}

// Query a set of TestMetadataRow for a list of tests
// which have the same same subRealm and sourceRef in a LUCI project.
type Query struct {
	Project   string
	SubRealms []string
	Predicate *pb.TestMetadataPredicate

	PageSize  int
	PageToken string
}

// Fetch rows from TestMetadata table.
// The returned rows have distinct (project, testID, refHash) combination.
// Lexicogrpahically minimum subRealm is selected to deduplicate.
func (q *Query) Fetch(ctx context.Context) (tmr []*TestMetadataRow, nextPageToken string, err error) {
	if q.PageSize <= 0 {
		panic("Can't use fetch with non-positive page size.")
	}

	err = q.run(ctx, func(row *TestMetadataRow) error {
		tmr = append(tmr, row)
		return nil
	})
	if err != nil {
		return
	}
	if len(tmr) == q.PageSize {
		lastRow := tmr[q.PageSize-1]
		nextPageToken = pagination.Token(lastRow.TestID, string(lastRow.RefHash), lastRow.SubRealm)
	}
	return
}

func parseQueryPageToken(pageToken string) (afterTestID, afterRefHash, afterSubRealm string, err error) {
	tokens, err := pagination.ParseToken(pageToken)
	if err != nil {
		return
	}
	if len(tokens) != 3 {
		err = pagination.InvalidToken(errors.Reason("expected 2 components, got %d", len(tokens)).Err())
		return
	}
	return tokens[0], tokens[1], tokens[2], nil
}

// Run the query and call f for each test metadata returned from the query.
func (q *Query) run(ctx context.Context, f func(tmd *TestMetadataRow) error) error {
	st, err := spanutil.GenerateStatement(queryTmpl, map[string]any{
		"pagination": len(q.PageToken) > 0,
		"hasLimit":   q.PageSize > 0,
	})
	if err != nil {
		return err
	}
	params := map[string]any{
		"project":   q.Project,
		"testIDs":   q.Predicate.TestIds,
		"subRealms": q.SubRealms,
	}
	if q.PageSize > 0 {
		params["limit"] = q.PageSize
	}
	if q.PageToken != "" {
		afterTestID, afterRefHash, afterSubRealm, err := parseQueryPageToken(q.PageToken)
		if err != nil {
			return err
		}
		params["afterTestID"] = afterTestID
		params["afterRefHash"] = []byte(afterRefHash)
		params["afterSubRealm"] = afterSubRealm
	}
	st.Params = spanutil.ToSpannerMap(params)

	var b spanutil.Buffer
	return spanutil.Query(ctx, st, func(row *spanner.Row) error {
		tmd := &TestMetadataRow{}
		var compressedTestMetadata spanutil.Compressed
		if err := b.FromSpanner(row,
			&tmd.Project,
			&tmd.TestID,
			&tmd.RefHash,
			&tmd.SubRealm,
			&compressedTestMetadata); err != nil {
			return err
		}
		tmd.TestMetadata = &pb.TestMetadata{}
		if err := proto.Unmarshal(compressedTestMetadata, tmd.TestMetadata); err != nil {
			return err
		}
		return f(tmd)
	})
}

var queryTmpl = template.Must(template.New("").Parse(`
	With filtered AS (
		SELECT
			Project,
			TestId,
			RefHash,
			min(SubRealm) as minSubRealm
		FROM TestMetadata
		WHERE Project = @project
			AND TestId in UNNEST(@testIDs)
			AND SubRealm in UNNEST(@subRealms)
		GROUP BY project, TestId, RefHash
		{{if .pagination}}
			HAVING (TestId > @afterTestID) OR
				(TestId = @afterTestID AND RefHash > @afterRefHash) OR
				(TestId = @afterTestID AND RefHash = @afterRefHash AND minSubRealm > @afterSubRealm)
		{{end}}
		ORDER BY TestId, RefHash, minSubRealm
		{{if .hasLimit}}LIMIT @limit{{end}}
	)
	SELECT
		tm.Project,
		tm.TestId,
		tm.RefHash,
		tm.SubRealm,
		tm.TestMetadata
	FROM filtered f
	JOIN TestMetadata tm ON f.Project = tm.Project
						AND f.TestId = tm.TestID
						AND f.RefHash = tm.RefHash
						AND f.minSubRealm = tm.SubRealm
	ORDER BY f.TestId, f.RefHash, f.minSubRealm
`))
