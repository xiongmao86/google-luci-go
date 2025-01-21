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

package alertgroups

import (
	"context"
	"testing"

	"cloud.google.com/go/spanner"
	"go.chromium.org/luci/common/testing/truth"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/server/span"
)

// AlertGroupBuilder is used to construct AlertGroup objects for tests.
type AlertGroupBuilder struct {
	alertGroup AlertGroup
}

// NewAlertGroupBuilder creates a new AlertGroupBuilder with default values.
// Intended for testing only.
func NewAlertGroupBuilder() *AlertGroupBuilder {
	return &AlertGroupBuilder{alertGroup: AlertGroup{
		Name:        "alertGroups/test-group",
		DisplayName: "Test Group",
		AlertNames:  []string{},
		CreateTime:  spanner.CommitTimestamp,
		UpdateTime:  spanner.CommitTimestamp,
	}}
}

// WithName sets the name of the alert group.
func (b *AlertGroupBuilder) WithName(name string) *AlertGroupBuilder {
	b.alertGroup.Name = name
	return b
}

// WithDisplayName sets the display name of the alert group.
func (b *AlertGroupBuilder) WithDisplayName(displayName string) *AlertGroupBuilder {
	b.alertGroup.DisplayName = displayName
	return b
}

// WithAlertNames sets the alert names in the alert group.
func (b *AlertGroupBuilder) WithAlertNames(alertNames []string) *AlertGroupBuilder {
	b.alertGroup.AlertNames = alertNames
	return b
}

// Build creates an AlertGroup object.
func (b *AlertGroupBuilder) Build() *AlertGroup {
	ag := b.alertGroup
	return &ag
}

// CreateInDB creates and stores the alert group in the database.
func (b *AlertGroupBuilder) CreateInDB(ctx context.Context, t testing.TB) *AlertGroup {
	t.Helper()
	alertGroup := b.Build()
	row := map[string]any{
		"Name":        alertGroup.Name,
		"DisplayName": alertGroup.DisplayName,
		"AlertNames":  alertGroup.AlertNames,
		"CreateTime":  alertGroup.CreateTime,
		"UpdateTime":  alertGroup.UpdateTime,
	}
	m := spanner.InsertOrUpdateMap("AlertGroups", row)
	ts, err := span.Apply(ctx, []*spanner.Mutation{m})
	assert.Loosely(t, err, should.BeNil, truth.LineContext())
	if alertGroup.CreateTime == spanner.CommitTimestamp {
		alertGroup.CreateTime = ts.UTC()
	}
	if alertGroup.UpdateTime == spanner.CommitTimestamp {
		alertGroup.UpdateTime = ts.UTC()
	}
	return alertGroup
}
