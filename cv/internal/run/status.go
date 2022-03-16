// Copyright 2020 The LUCI Authors.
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

package run

import (
	"context"

	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/cv/internal/common"
)

// IsEnded returns true if the given status is final.
func IsEnded(status Status) bool {
	return status&Status_ENDED_MASK == Status_ENDED_MASK
}

var finalStatuses = []Status{Status_SUCCEEDED, Status_CANCELLED, Status_FAILED}

// Checker exports methods to check the status of a run.
type Checker struct{}

// IsRunEnded checks whether the given run is in a final status.
func (c *Checker) IsRunEnded(ctx context.Context, id common.RunID) (bool, error) {
	r := &Run{ID: id}
	if err := datastore.Get(ctx, r); err != nil {
		return false, err
	}
	return IsEnded(r.Status), nil
}
