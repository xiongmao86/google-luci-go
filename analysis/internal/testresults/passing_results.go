// Copyright 2025 The LUCI Authors.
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

package testresults

import (
	"context"
	"fmt"
	"time"

	"cloud.google.com/go/spanner"

	pb "go.chromium.org/luci/analysis/proto/v1"
	"go.chromium.org/luci/server/span"
)

// ReadPassingRootInvocationsBySourceOptions specifies options for ReadPassingRootInvocationsBySource.
type ReadPassingRootInvocationsBySourceOptions struct {
	// The LUCI Project.
	Project string
	// The sub-realms the user is authorized to query.
	SubRealms []string
	// The test ID.
	TestID string
	// The variant hash.
	VariantHash string
	// The hash of the source ref (e.g. git branch or Android build branch).
	SourceRefHash []byte
	// The maximum source position to search for passes at or before.
	MaxSourcePosition int64
	// Only passes after this time will be considered.
	AfterTime time.Time
	// The maximum number of root invocation IDs to return.
	Limit int
}

// ReadPassingRootInvocationsBySource reads recent passing root invocation IDs for a given
// test variant, ordered by proximity to a given source position.
// This function queries the TestResultsBySourcePosition table.
// Must be called in a Spanner transactional context.
func ReadPassingRootInvocationsBySource(ctx context.Context, opts ReadPassingRootInvocationsBySourceOptions) ([]string, error) {
	stmt := spanner.NewStatement(`
		SELECT t.RootInvocationId
		FROM TestResultsBySourcePosition AS t
		WHERE t.Project = @project
		  AND t.SubRealm IN UNNEST(@subRealms)
		  AND t.TestId = @testId
		  AND t.VariantHash = @variantHash
		  AND t.SourceRefHash = @sourceRefHash
		  AND t.SourcePosition <= @maxSourcePosition
		  AND t.PartitionTime > @afterTime
		  AND t.Status = @passStatus
		GROUP BY t.RootInvocationId
		ORDER BY MAX(t.SourcePosition) DESC
		LIMIT @limit
	`)
	stmt.Params = map[string]interface{}{
		"project":           opts.Project,
		"subRealms":         opts.SubRealms,
		"testId":            opts.TestID,
		"variantHash":       opts.VariantHash,
		"sourceRefHash":     opts.SourceRefHash,
		"maxSourcePosition": opts.MaxSourcePosition,
		"afterTime":         opts.AfterTime,
		"passStatus":        int64(pb.TestResultStatus_PASS),
		"limit":             opts.Limit,
	}

	var results []string
	err := span.Query(ctx, stmt).Do(func(r *spanner.Row) error {
		var rootInvocationID string
		if err := r.Columns(&rootInvocationID); err != nil {
			return fmt.Errorf("read root invocation id column: %w", err)
		}
		results = append(results, rootInvocationID)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("querying recent passes by source: %w", err)
	}
	return results, nil
}

// ReadPassingRootInvocationsChronologicalOptions specifies options for ReadPassingRootInvocationsChronological.
type ReadPassingRootInvocationsChronologicalOptions struct {
	// The LUCI Project.
	Project string
	// The sub-realms the user is authorized to query.
	SubRealms []string
	// The test ID.
	TestID string
	// The variant hash.
	VariantHash string
	// The time to search for passes before.
	BeforeTime time.Time
	// The time to search for passes after.
	AfterTime time.Time
	// A set of root invocation IDs to exclude from the results.
	ExcludeIDs map[string]struct{}
	// The maximum number of root invocation IDs to return.
	Limit int
}

// ReadPassingRootInvocationsChronological reads recent passing root invocation IDs for a given
// test variant, ordered chronologically.
// This function queries the TestResults table.
// Must be called in a Spanner transactional context.
func ReadPassingRootInvocationsChronological(ctx context.Context, opts ReadPassingRootInvocationsChronologicalOptions) ([]string, error) {
	excludeIDs := make([]string, 0, len(opts.ExcludeIDs))
	for id := range opts.ExcludeIDs {
		excludeIDs = append(excludeIDs, id)
	}

	stmt := spanner.NewStatement(`
		SELECT t.IngestedInvocationId
		FROM TestResults AS t
		WHERE t.Project = @project
		  AND t.SubRealm IN UNNEST(@subRealms)
		  AND t.TestId = @testId
		  AND t.VariantHash = @variantHash
		  AND t.PartitionTime < @beforeTime
		  AND t.PartitionTime > @afterTime
		  AND t.StatusV2 = @passStatusV2
		  AND t.IngestedInvocationId NOT IN UNNEST(@excludeIds)
		GROUP BY t.IngestedInvocationId
		ORDER BY MAX(t.PartitionTime) DESC
		LIMIT @limit
	`)
	stmt.Params = map[string]interface{}{
		"project":      opts.Project,
		"subRealms":    opts.SubRealms,
		"testId":       opts.TestID,
		"variantHash":  opts.VariantHash,
		"beforeTime":   opts.BeforeTime,
		"afterTime":    opts.AfterTime,
		"passStatusV2": int64(pb.TestResult_PASSED),
		"excludeIds":   excludeIDs,
		"limit":        opts.Limit,
	}

	var results []string
	err := span.Query(ctx, stmt).Do(func(r *spanner.Row) error {
		var ingestedInvocationID string
		if err := r.Columns(&ingestedInvocationID); err != nil {
			return fmt.Errorf("read ingested invocation id column: %w", err)
		}
		results = append(results, ingestedInvocationID)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("querying recent passes chronologically: %w", err)
	}
	return results, nil
}
