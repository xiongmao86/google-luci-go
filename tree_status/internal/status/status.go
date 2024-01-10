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

// Pacakge status manages status values.
package status

import (
	"context"
	"time"

	"cloud.google.com/go/spanner"
	"google.golang.org/api/iterator"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/span"
	pb "go.chromium.org/luci/tree_status/proto/v1"
)

type Status struct {
	Status     pb.GeneralState
	Message    string
	CreateUser string
	CreateTime time.Time
}

// Create creates a status entry in the Spanner Database.
// The status.CreateTime value will be updated by this function.
// Must be called with an active RW transaction in the context.
func Create(ctx context.Context, project, treeName string, status *Status) {
	row := map[string]any{
		"Project":    project,
		"TreeName":   treeName,
		"Status":     int64(status.Status),
		"Message":    status.Message,
		"CreateUser": status.CreateUser,
		"CreateTime": status.CreateTime,
	}
	span.BufferWrite(ctx, spanner.InsertOrUpdateMap("Status", row))
}

func GetLatest(ctx context.Context, project, treeName string) (*Status, error) {
	stmt := spanner.NewStatement(`
		SELECT
			Status,
			Message,
			CreateUser,
			CreateTime
		FROM Status
		WHERE
			Project = @project AND
			TreeName = @treeName
		ORDER BY CreateTime DESC
		LIMIT 1`)
	stmt.Params["project"] = project
	stmt.Params["treeName"] = treeName
	iter := span.Query(ctx, stmt)
	row, err := iter.Next()
	defer iter.Stop()
	if err == iterator.Done {

	} else if err != nil {
		return nil, errors.Annotate(err, "get latest status").Err()
	}
	status := &Status{}
	row.Column(0, &status.Status)
	row.Column(1, &status.Message)
	row.Column(2, &status.CreateUser)
	row.Column(3, &status.CreateTime)
	return status, nil
}
