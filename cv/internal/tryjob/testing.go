// Copyright 2021 The LUCI Authors.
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

	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/cv/internal/common"
)

// TestPutMaps puts test tryjobMaps for tests only.
//
// DO NOT CALL this function outside of unittests, this is not a correct way to
// store tryjobMaps in datastore.
func MustCreateTryjobMap(ctx context.Context, eids []ExternalID, ids []common.TryjobID) error {
	if len(eids) != len(ids) {
		panic("eids and ids need to have the same length")
	}
	tjms := make([]tryjobMap, len(ids))
	for i := range tjms {
		tjms[i] = tryjobMap{ExternalID: eids[i], InternalID: ids[i]}
	}
	return datastore.Put(ctx, tjms)
}
