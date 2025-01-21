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

package alertgroups

import (
	"fmt"
	"testing"

	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/luci_notify/internal/testutil"
	"go.chromium.org/luci/server/span"

	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestAlertGroups(t *testing.T) {
	ftt.Run("Create", t, func(t *ftt.Test) {
		ctx := testutil.SpannerTestContext(t)
		alertGroup := &AlertGroup{
			Name:        "alertGroups/test-group",
			DisplayName: "Test Group",
			AlertNames:  []string{"alerts/1", "alerts/2"},
		}

		ts, err := Create(ctx, alertGroup)
		assert.Loosely(t, err, should.BeNil)
		alertGroup.CreateTime = ts
		alertGroup.UpdateTime = ts

		storedAlertGroup, err := Read(span.Single(ctx), alertGroup.Name)
		assert.Loosely(t, err, should.BeNil)
		assert.Loosely(t, storedAlertGroup, should.Match(alertGroup))
	})

	ftt.Run("Read", t, func(t *ftt.Test) {
		ctx := testutil.SpannerTestContext(t)
		original := NewAlertGroupBuilder().CreateInDB(ctx, t)
		readAlertGroup, err := Read(span.Single(ctx), original.Name)

		assert.Loosely(t, err, should.BeNil)
		assert.Loosely(t, readAlertGroup, should.Match(original))
	})

	ftt.Run("Update", t, func(t *ftt.Test) {
		ctx := testutil.SpannerTestContext(t)
		original := NewAlertGroupBuilder().CreateInDB(ctx, t)

		update := &AlertGroup{
			Name:        original.Name,
			DisplayName: "Updated Test Group 3",
			AlertNames:  []string{"alerts/2", "alerts/3"},
		}

		ts, err := Update(span.Single(ctx), update)
		assert.Loosely(t, err, should.BeNil)
		update.CreateTime = original.CreateTime
		update.UpdateTime = ts

		storedAlertGroup, err := Read(span.Single(ctx), update.Name)
		assert.Loosely(t, err, should.BeNil)
		assert.Loosely(t, storedAlertGroup, should.Match(update))

	})

	ftt.Run("ListAlertGroups", t, func(t *ftt.Test) {
		ctx := testutil.SpannerTestContext(t)
		// Create a few alert groups for listing tests.
		_ = NewAlertGroupBuilder().WithName("alertGroups/1").CreateInDB(ctx, t)
		_ = NewAlertGroupBuilder().WithName("alertGroups/2").CreateInDB(ctx, t)

		alertGroups, nextPageToken, err := ListAlertGroups(span.Single(ctx), 100, "", "") // Get all
		assert.Loosely(t, err, should.BeNil)
		for _, alertGroup := range alertGroups {
			fmt.Println(alertGroup.Name)
		}
		assert.Loosely(t, nextPageToken, should.BeEmpty)
		assert.Loosely(t, len(alertGroups), should.Equal(2))

		// TODO: Add tests for filtering and paging when implemented in ListAlertGroups.

	})

	ftt.Run("Delete", t, func(t *ftt.Test) {
		ctx := testutil.SpannerTestContext(t)
		original := NewAlertGroupBuilder().CreateInDB(ctx, t)
		err := Delete(ctx, original.Name)
		assert.Loosely(t, err, should.BeNil)

		_, err = Read(span.Single(ctx), original.Name)
		assert.Loosely(t, err, should.Equal(ErrNotExists))
	})

	ftt.Run("Etag", t, func(t *ftt.Test) {

		alertGroup := &AlertGroup{
			DisplayName: "My Group",
			AlertNames:  []string{"alerts/1", "alerts/2"},
		}

		etag := alertGroup.Etag()
		assert.Loosely(t, etag, should.NotBeEmpty)

		alertGroup.AlertNames = append(alertGroup.AlertNames, "alerts/3")
		newEtag := alertGroup.Etag()
		assert.Loosely(t, etag, should.NotEqual(newEtag))
	})
}
