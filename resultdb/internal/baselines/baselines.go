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

package baselines

import (
	"context"
	"time"

	"cloud.google.com/go/spanner"

	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/resultdb/internal/spanutil"
)

type Baseline struct {
	Project         string
	BaselineID      string
	LastUpdatedTime time.Time
	CreationTime    time.Time
}

// NotFound is the error returned by Read if the row could not be found.
var NotFound = errors.New("baseline not found")

// Read reads the baseline with the given LUCI project and baseline ID.
// If the row does not exist, the error NotFound is returned.
func Read(ctx context.Context, project string, baselineID string) (*Baseline, error) {
	key := spanner.Key{project, baselineID}

	var proj, bID string
	var lastUpdatedTime, creationTime time.Time
	err := spanutil.ReadRow(ctx, "Baselines", key, map[string]any{
		"Project":         &proj,
		"BaselineId":      &bID,
		"LastUpdatedTime": &lastUpdatedTime,
		"CreationTime":    &creationTime,
	})
	// Rows that are not present are returned with codes.NotFound and a "not found" description.
	// This can be parsed with spanner.ErrorCode(err) and checking codes.NotFound when determining
	// whether to create new.
	if err != nil {
		if spanner.ErrCode(err) == codes.NotFound {
			err = NotFound
		}
		return &Baseline{}, err
	}
	res := &Baseline{
		Project:         proj,
		BaselineID:      bID,
		LastUpdatedTime: lastUpdatedTime,
		CreationTime:    creationTime,
	}
	return res, nil
}

// Create returns a Spanner mutation that creates the baseline, setting CreationTime and LastUpdatedTime to spanner.CommitTimestamp
func Create(project string, baselineID string) *spanner.Mutation {
	// Returns mutation that creates baseline, setting CreationTime and LastUpdatedTime to spanner.CommitTimestamp.
	row := map[string]any{
		"Project":         project,
		"BaselineId":      baselineID,
		"LastUpdatedTime": spanner.CommitTimestamp,
		"CreationTime":    spanner.CommitTimestamp,
	}
	return spanutil.InsertMap("Baselines", row)
}
