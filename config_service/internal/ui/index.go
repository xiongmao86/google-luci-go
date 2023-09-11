// Copyright 2023 The LUCI Authors.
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

package ui

import (
	"context"
	"fmt"
	"slices"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/config"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/router"
	"go.chromium.org/luci/server/templates"

	"go.chromium.org/luci/config_service/internal/acl"
	"go.chromium.org/luci/config_service/internal/model"
)

func indexPage(c *router.Context) error {
	ctx := c.Request.Context()

	sets, err := getAllAccessibleConfigSets(ctx)
	if err != nil {
		return status.Errorf(codes.Internal, "%s", err)
	}
	configSets, attempts, err := loadConfigSetsAndAttempts(ctx, sets)
	if err != nil {
		return status.Errorf(codes.Internal, "%s", err)
	}

	templates.MustRender(ctx, c.Writer, "pages/index.html", map[string]any{
		"ConfigSets": configSets,
		"Attempts":   attempts,
	})
	return nil
}

func getAllAccessibleConfigSets(ctx context.Context) ([]config.Set, error) {
	q := datastore.NewQuery(model.ConfigSetKind).KeysOnly(true)
	var keys []*datastore.Key
	switch err := datastore.GetAll(ctx, q, &keys); {
	case err != nil:
		return nil, fmt.Errorf("failed to load all config set keys: %w", err)
	case len(keys) == 0:
		return nil, nil
	}

	configSetNames := make([]config.Set, len(keys))
	for i, key := range keys {
		configSetNames[i] = config.Set(key.StringID())
	}
	slices.Sort(configSetNames)
	hasAccess, err := acl.CanReadConfigSets(ctx, configSetNames)
	if err != nil {
		return nil, fmt.Errorf("failed to check access: %w", err)
	}
	ret := configSetNames[:0]
	for i, cs := range configSetNames {
		if hasAccess[i] {
			ret = append(ret, cs)
		}
	}
	return ret, nil
}

func loadConfigSetsAndAttempts(ctx context.Context, sets []config.Set) ([]*model.ConfigSet, []*model.ImportAttempt, error) {
	if len(sets) == 0 {
		return nil, nil, nil
	}

	configSets := make([]*model.ConfigSet, len(sets))
	attempts := make([]*model.ImportAttempt, len(sets))
	for i, cs := range sets {
		configSets[i] = &model.ConfigSet{
			ID: cs,
		}
		attempts[i] = &model.ImportAttempt{
			ConfigSet: datastore.KeyForObj(ctx, configSets[i]),
		}
	}
	if err := datastore.Get(ctx, configSets, attempts); err != nil {
		return nil, nil, fmt.Errorf("failed to load config sets and attempts: %w", err)
	}
	return configSets, attempts, nil
}
