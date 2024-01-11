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

// Package status manages status values.
package status

import (
	"context"
	"time"

	"cloud.google.com/go/spanner"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/span"

	pb "go.chromium.org/luci/tree_status/proto/v1"
)

// NotExistsErr is returned when the requested object was not found in the database.
var NotExistsErr error = errors.New("status value was not found")

// Status mirrors the structure of status values in the database.
type Status struct {
	// The general state of the tree.
	GeneralStatus pb.GeneralState
	// The message explaining details about the status.
	Message string
	// The username of the user who added this.  Will be
	// set to 'user' after the username TTL (of 30 days).
	CreateUser string
	// The time the status update was made.
	CreateTime time.Time
}

// Create creates a status entry in the Spanner Database.
// The status.CreateTime value will be updated by this function.
// Must be called with an active RW transaction in the context.
func Create(ctx context.Context, project, treeName string, status *Status) *spanner.Mutation {
	row := map[string]any{
		"Project":       project,
		"TreeName":      treeName,
		"GeneralStatus": int64(status.GeneralStatus),
		"Message":       status.Message,
		"CreateUser":    status.CreateUser,
		"CreateTime":    status.CreateTime,
	}
	return spanner.InsertOrUpdateMap("Status", row)
}

// Get retrieves a status update from the database given the exact time the status update was made.
func Get(ctx context.Context, project, treeName string, createTime time.Time) (*Status, error) {
	row, err := span.ReadRow(ctx, "Status", spanner.Key{project, treeName, createTime}, []string{"GeneralStatus", "Message", "CreateUser", "CreateTime"})
	if err != nil {
		if spanner.ErrCode(err) == codes.NotFound {
			return nil, NotExistsErr
		}
		return nil, errors.Annotate(err, "get status").Err()
	}
	return fromRow(row)
}

// GetLatest retrieves the most recent status update for a tree from the database.
func GetLatest(ctx context.Context, project, treeName string) (*Status, error) {
	stmt := spanner.NewStatement(`
		SELECT
			GeneralStatus,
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
	if errors.Is(err, iterator.Done) {
		return nil, NotExistsErr
	} else if err != nil {
		return nil, errors.Annotate(err, "get latest status").Err()
	}
	return fromRow(row)
}

// ListOptions allows specifying extra options to the List method.
type ListOptions struct {
	// The offset into the list of statuses in the database to start reading at.
	Offset int64
	// The maximum number of items to return from the database.
	// If left as 0, the value of 100 will be used.
	Limit int64
}

// List retrieves a list of status values from the database.  Status values are listed in reverse
// CreateTime order (i.e. most recently created first).
// The options argument may be nil to use default options.
func List(ctx context.Context, project, treeName string, options *ListOptions) ([]*Status, bool, error) {
	if options == nil {
		options = &ListOptions{}
	}
	if options.Limit == 0 {
		options.Limit = 100
	}

	stmt := spanner.NewStatement(`
		SELECT
			GeneralStatus,
			Message,
			CreateUser,
			CreateTime
		FROM Status
		WHERE
			Project = @project AND
			TreeName = @treeName
		ORDER BY CreateTime DESC
		LIMIT @limit
		OFFSET @offset`)
	stmt.Params["project"] = project
	stmt.Params["treeName"] = treeName
	// Read one extra result to detect whether there is a next page.
	stmt.Params["limit"] = options.Limit + 1
	stmt.Params["offset"] = options.Offset

	iter := span.Query(ctx, stmt)

	statusList := []*Status{}
	if err := iter.Do(func(row *spanner.Row) error {
		status, err := fromRow(row)
		statusList = append(statusList, status)
		return err
	}); err != nil {
		return nil, false, errors.Annotate(err, "list status").Err()
	}
	hasNextPage := false
	if int64(len(statusList)) > options.Limit {
		statusList = statusList[:options.Limit]
		hasNextPage = true
	}
	return statusList, hasNextPage, nil
}

func fromRow(row *spanner.Row) (*Status, error) {
	status := &Status{}
	generalStatus := int64(0)
	if err := row.Column(0, &generalStatus); err != nil {
		return nil, errors.Annotate(err, "error reading GeneralStatus column").Err()
	}
	status.GeneralStatus = pb.GeneralState(generalStatus)
	if err := row.Column(1, &status.Message); err != nil {
		return nil, errors.Annotate(err, "error reading Message column").Err()
	}
	if err := row.Column(2, &status.CreateUser); err != nil {
		return nil, errors.Annotate(err, "error reading CreateUser column").Err()
	}
	if err := row.Column(3, &status.CreateTime); err != nil {
		return nil, errors.Annotate(err, "error reading CreateTime column").Err()
	}
	return status, nil
}
