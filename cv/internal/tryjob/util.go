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

package tryjob

import (
	"context"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/cv/internal/common"
)

// LoadTryjobs loads the tryjobs with the given ids from datastore.
//
// Returns them both as a slice and as a map keyed by ID.
func LoadTryjobs(ctx context.Context, ids []int64) ([]*Tryjob, map[common.TryjobID]*Tryjob, error) {
	tryjobs := make([]*Tryjob, len(ids))
	tryjobMap := make(map[common.TryjobID]*Tryjob, len(ids))
	for i, tjid := range ids {
		tj := &Tryjob{ID: common.TryjobID(tjid)}
		tryjobs[i] = tj
		tryjobMap[common.TryjobID(tjid)] = tj
	}
	if err := datastore.Get(ctx, tryjobs); err != nil {
		return nil, nil, errors.Annotate(err, "failed to load tryjobs").Tag(transient.Tag).Err()
	}
	return tryjobs, tryjobMap, nil
}
