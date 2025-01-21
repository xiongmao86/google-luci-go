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

// Package alertgroups manages alert group values in the database.
package alertgroups

import (
	"context"
	"fmt"
	"hash/fnv"
	"time"

	"cloud.google.com/go/spanner"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/span"
)

var ErrNotExists = errors.New("AlertGroup does not exist.")

// AlertGroup mirrors the structure of alert group values in the database.
type AlertGroup struct {
	// The resource name of this alert group.
	// Format: alertGroups/{alert_group}
	Name string

	// The user-specified title of the alert group.
	DisplayName string

	// The list of alert names that belong to this group.
	// Format: alerts/{alert_key}
	AlertNames []string

	CreateTime time.Time
	UpdateTime time.Time
}

// Read retrieves a specific alert group from the database.
func Read(ctx context.Context, name string) (*AlertGroup, error) {
	stmt := spanner.NewStatement(`
		SELECT
			Name,
			DisplayName,
			AlertNames,
			CreateTime,
			UpdateTime
		FROM AlertGroups
		WHERE
			Name = @name`)
	stmt.Params["name"] = name

	iter := span.Query(ctx, stmt)

	alertGroup := &AlertGroup{}
	exists := false
	if err := iter.Do(func(row *spanner.Row) error {
		exists = true
		return fromRow(row, alertGroup)
	}); err != nil {
		return nil, errors.Annotate(err, "read alert group").Err()
	}

	if !exists {
		return nil, ErrNotExists
	}

	return alertGroup, nil
}

func fromRow(row *spanner.Row, alertGroup *AlertGroup) error {
	if err := row.ColumnByName("Name", &alertGroup.Name); err != nil {
		return errors.Annotate(err, "reading Name").Err()
	}
	if err := row.ColumnByName("DisplayName", &alertGroup.DisplayName); err != nil {
		return errors.Annotate(err, "reading DisplayName").Err()
	}
	if err := row.ColumnByName("AlertNames", &alertGroup.AlertNames); err != nil {
		return errors.Annotate(err, "reading AlertNames").Err()
	}
	if err := row.ColumnByName("CreateTime", &alertGroup.CreateTime); err != nil {
		return errors.Annotate(err, "reading CreateTime").Err()
	}
	if err := row.ColumnByName("UpdateTime", &alertGroup.UpdateTime); err != nil {
		return errors.Annotate(err, "reading UpdateTime").Err()
	}
	return nil
}

// Create creates a new alert group in the database.
func Create(ctx context.Context, alertGroup *AlertGroup) (time.Time, error) {
	alertGroup.CreateTime = spanner.CommitTimestamp
	alertGroup.UpdateTime = spanner.CommitTimestamp
	m, err := createMutation(alertGroup)
	if err != nil {
		return time.Time{}, err
	}

	ts, err := span.Apply(ctx, []*spanner.Mutation{m})
	return ts, errors.Annotate(err, "create alert group").Err()
}

func createMutation(alertGroup *AlertGroup) (*spanner.Mutation, error) {

	row := map[string]any{
		"Name":        alertGroup.Name,
		"DisplayName": alertGroup.DisplayName,
		"AlertNames":  alertGroup.AlertNames,
		"CreateTime":  alertGroup.CreateTime,
		"UpdateTime":  alertGroup.UpdateTime,
	}
	return spanner.InsertMap("AlertGroups", row), nil
}

// Update updates an existing alert group in the database.
func Update(ctx context.Context, alertGroup *AlertGroup) (time.Time, error) {
	alertGroup.UpdateTime = spanner.CommitTimestamp
	m, err := updateMutation(alertGroup)
	if err != nil {
		return time.Time{}, err
	}

	ts, err := span.Apply(ctx, []*spanner.Mutation{m})
	return ts, errors.Annotate(err, "update alert group").Err()
}

func updateMutation(alertGroup *AlertGroup) (*spanner.Mutation, error) {

	row := map[string]any{
		"Name":        alertGroup.Name,
		"DisplayName": alertGroup.DisplayName,
		"AlertNames":  alertGroup.AlertNames,
		"UpdateTime":  alertGroup.UpdateTime,
	}
	return spanner.UpdateMap("AlertGroups", row), nil
}

// Delete deletes an alert group from the database.
func Delete(ctx context.Context, name string) error {
	_, err := span.Apply(ctx, []*spanner.Mutation{spanner.Delete("AlertGroups", spanner.Key{name})})
	return errors.Annotate(err, "delete alert group").Err()
}

// Etag generates an etag for an alert group.
func (a *AlertGroup) Etag() string {
	h := fnv.New32a()
	// Ignoring errors - writing to hash never fails.
	_, _ = h.Write([]byte(a.DisplayName))
	for _, alertName := range a.AlertNames {
		_, _ = h.Write([]byte(alertName))
	}
	return fmt.Sprintf("W/\"%x\"", h.Sum32())
}

// ListAlertGroups retrieves alert groups from the database.
// Optionally supports filtering by display name.
func ListAlertGroups(ctx context.Context, pageSize int, pageToken string, filter string) ([]*AlertGroup, string, error) {

	// Construct the base query
	query := `SELECT Name, DisplayName, AlertNames, CreateTime, UpdateTime FROM AlertGroups`

	// Add filtering if specified
	if filter != "" {

	}

	// TODO: Implement paging

	stmt := spanner.NewStatement(query)

	// Execute the query.
	iter := span.Query(ctx, stmt)

	alertGroups := []*AlertGroup{}
	var nextPageToken string
	err := iter.Do(func(row *spanner.Row) error {
		alertGroup := &AlertGroup{}
		err := fromRow(row, alertGroup)
		if err != nil {
			return err
		}
		alertGroups = append(alertGroups, alertGroup)
		// TODO: Implement proper paging handling here with nextPageToken logic.
		return nil
	})
	if err != nil {
		return nil, "", errors.Annotate(err, "list alert groups").Err()
	}
	return alertGroups, nextPageToken, nil

}
