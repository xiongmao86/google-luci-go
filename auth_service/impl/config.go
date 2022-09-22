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

package impl

import (
	"context"

	"go.chromium.org/luci/auth_service/impl/model"
	"go.chromium.org/luci/common/data/stringset"
)

func UpdateAllowlistConfig(ctx context.Context, cfgAllowlists []model.AuthIPAllowlist) error {
	// form two sets (one is of names of allowlists from config, one is from datastore)
	// compare sets (union for similar, diff for deletion)
	// compile list of deletes, updates, creates
	// batch process operations...?
	dsAllowlists, err := model.GetAllAuthIPAllowlists(ctx)
	if err != nil {
		return err
	}
	// convert dsAllowlists to map
	// create set from allowlist names
	dsAllowlistMap := make(map[string]*model.AuthIPAllowlist, len(dsAllowlists))
	dsAllowlistSet := stringset.New(len(dsAllowlists))
	for _, al := range dsAllowlists {
		dsAllowlistSet.Add(al.ID)
		dsAllowlistMap[al.ID] = al
	}

	// for _, al := range cfgAllowlists {
	// 	cfgAllowlistSet.Add(al.ID)
	// 	cfgAllowlistMap[al.ID] = al
	// }

	// compare sets
	// Intersect --> update only
	// Difference --> create || delete
	

	return nil
}