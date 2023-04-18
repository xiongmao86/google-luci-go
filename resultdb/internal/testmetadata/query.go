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

package testmetadata

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"google.golang.org/protobuf/proto"

	"cloud.google.com/go/spanner"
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
	TestIDs   []string
	SourceRef *pb.SourceRef
	SubRealm  string
}

// RefHash returns a short hash of the ref.
func RefHash(sr *pb.SourceRef) ([]byte, error) {
	var result [32]byte
	switch sr.System {
	case pb.SourceRef_GIT:
		result = sha256.Sum256([]byte(string(sr.System) + "\n" + sr.Git.Host + "\n" + sr.Git.Project + "\n" + sr.Git.Ref))
	default:
		return nil, errors.New("unknown system %s")
	}
	return result[:8], nil
}

// Run the query and returned the query results.
func (q *Query) Run(ctx context.Context, f func(testID string, tmd *TestMetadataRow) error) error {
	refHash, err := RefHash(q.SourceRef)
	if err != nil {
		return err
	}
	st := spanner.NewStatement(`
		SELECT
		 tm.Project,
		 tm.TestId,
		 tm.RefHash,
		 tm.SubRealm,
		 tm.LastUpdated,
		 tm.TestMetadata,
		 tm.Position,
		FROM TestMetadata tm
		WHERE tm.Project = @project
			AND tm.TestId in UNNEST(@testIDs)
			AND tm.RefHash = @refHash
		 	AND tm.SubRealm = @subRealm`)
	st.Params = spanutil.ToSpannerMap(map[string]any{
		"project":  q.Project,
		"testIDs":  q.TestIDs,
		"refHash":  refHash,
		"subRealm": q.SubRealm,
	})
	var b spanutil.Buffer
	return spanutil.Query(ctx, st, func(row *spanner.Row) error {
		tmd := &TestMetadataRow{}
		var compressedTestMetadata spanutil.Compressed
		var position spanner.NullInt64
		if err := b.FromSpanner(row,
			&tmd.Project,
			&tmd.TestID,
			&tmd.RefHash,
			&tmd.SubRealm,
			&tmd.LastUpdated,
			&compressedTestMetadata,
			&position); err != nil {
			return err
		}
		tmd.TestMetadata = &pb.TestMetadata{}
		if err := proto.Unmarshal(compressedTestMetadata, tmd.TestMetadata); err != nil {
			return err
		}
		tmd.Position = uint64(position.Int64)
		return f(tmd.TestID, tmd)
	})
}
