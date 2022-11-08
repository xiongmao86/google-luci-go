// Copyright 2022 The LUCI Authors.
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

package datastoreutil

import (
	"context"
	"time"

	"go.chromium.org/luci/bisection/model"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/datastore"
)

// CountLatestRevertsCreated returns the number of reverts created within
// the last number of hours
func CountLatestRevertsCreated(c context.Context, hours int64) (int64, error) {
	// Set up query to get the suspects with a revert create time
	// within the last hours specified
	now := clock.Now(c)
	cutoffTime := now.Add(-time.Hour * time.Duration(hours))
	q := datastore.NewQuery("Suspect").
		Gt("revert_create_time", cutoffTime).
		Lte("revert_create_time", now)

	suspects := []*model.Suspect{}
	err := datastore.GetAll(c, q, &suspects)
	if err != nil {
		err = errors.Annotate(err, "failed getting latest reverts created").Err()
		return 0, err
	}

	// Only count suspects with non-empty revert URLs
	var count int64 = 0
	for _, suspect := range suspects {
		if suspect.RevertURL != "" {
			count += 1
		}
	}

	return count, nil
}

// CountLatestRevertsCommitted returns the number of reverts committed within
// the last number of hours
func CountLatestRevertsCommitted(c context.Context, hours int64) (int64, error) {
	cutoffTime := clock.Now(c).Add(-time.Hour * time.Duration(hours))
	q := datastore.NewQuery("Suspect").
		Eq("is_revert_committed", true).
		Gt("revert_commit_time", cutoffTime)

	count, err := datastore.Count(c, q)
	if err != nil {
		err = errors.Annotate(err, "failed counting latest reverts committed").Err()
		return 0, err
	}

	return count, nil
}
