// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package realmsinternals

import (
	"context"
	"fmt"
	"sync"

	"go.chromium.org/luci/auth_service/impl/model"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/config"
	"go.chromium.org/luci/config/cfgclient"
	"go.chromium.org/luci/gae/service/info"
	"go.chromium.org/luci/server/auth/realms"
	"golang.org/x/sync/errgroup"
)

type RealmsCfgRev struct {
	projectId    string
	configRev    string
	configDigest string

	// Thes two are mutually exclusive
	configBody []byte
	permsRev   string
}

const (
	Cria             = "services/chrome-infra-auth"
	CriaDev          = "services/chrome-infra-auth-dev"
	RealmsCfgPath    = "realms.cfg"
	RealmsDevCfgPath = "realms-dev.cfg"
)

type cfgPathHook func(context.Context) string

func CheckConfigChanges(latest []*RealmsCfgRev, stored []*RealmsCfgRev) {
	// TODO(cjacomet): Implement
}

func UpdateRealms(revs []*RealmsCfgRev) {
	// TODO(cjacomet): Implement
}

// getConfigs fetches the configs concurrently, returning the latest configs from luci-cfg, the stored
// config meta from datastore separately.
//
// Errors
//
//	ErrNoConfig -- config is not found
//	datastore.ErrNoSuchEntity -- there is no meta entity found in DS.
//	annotated error -- for all other errors
func getConfigs(ctx context.Context, cfghook cfgPathHook, devserverHook func(context.Context) bool) ([]*RealmsCfgRev, []*RealmsCfgRev, error) {
	projects, err := cfgclient.ProjectsWithConfig(ctx, cfghook(ctx))
	if err != nil {
		return nil, nil, err
	}

	// client to fetch configs
	client := cfgclient.Client(ctx)

	latestRevs := make([]*RealmsCfgRev, len(projects)+1)

	eg, childCtx := errgroup.WithContext(ctx)

	latestConfigs := make(map[string]*config.Config, len(projects)+1)

	cfgMutex := sync.RWMutex{}

	storedMeta := []*model.AuthProjectRealmsMeta{}

	self := Cria
	if devserverHook(ctx) {
		self = CriaDev
	}

	// Get Project Metadata configs stored in datastore
	eg.Go(func() error {
		storedMeta, err = model.GetAllAuthProjectRealmsMeta(ctx)
		if err != nil {
			return err
		}
		return nil
	})

	// Get self config i.e. services/chrome-infra-auth/realms.cfg
	eg.Go(func() error {
		return getLatestConfig(childCtx, client, self, latestConfigs, &cfgMutex, cfghook)

	})
	// Get Project Configs
	for _, project := range projects {
		project := project
		eg.Go(func() error {
			return getLatestConfig(childCtx, client, project, latestConfigs, &cfgMutex, cfghook)
		})
	}

	err = eg.Wait()
	if err != nil {
		return nil, nil, err
	}

	storedRevs := make([]*RealmsCfgRev, len(storedMeta))

	idx := 0
	for projectId, cfg := range latestConfigs {
		latestRevs[idx] = &RealmsCfgRev{
			projectId:    projectId,
			configRev:    cfg.Revision,
			configDigest: cfg.ContentHash,
			configBody:   []byte(cfg.Content),
		}
		idx++
	}

	for i, meta := range storedMeta {
		storedRevs[i] = &RealmsCfgRev{
			projectId:    meta.ID,
			configRev:    meta.ConfigRev,
			configDigest: meta.ConfigDigest,
			permsRev:     meta.PermsRev,
		}
	}

	if err != nil {
		return nil, nil, err
	}

	return latestRevs, storedRevs, nil
}

// GetConfigs fetches the latest configs and the stored configs concurrently.
func GetConfigs(ctx context.Context) ([]*RealmsCfgRev, []*RealmsCfgRev, error) {
	return getConfigs(ctx, cfgPath, info.IsDevAppServer)
}

// getLatestConfig fetches the most up to date realms.cfg for a given project, unless
// fetching the config for self, in which case it fetches the service config. The configs are
// written to a map mapping K: project name (string) -> V: *config.Config.
func getLatestConfig(ctx context.Context, client config.Interface, project string,
	configs map[string]*config.Config, cfgMutex *sync.RWMutex, cfghook cfgPathHook) error {
	var cfg *config.Config
	var err error
	if project == Cria || project == CriaDev {
		cfg, err = client.GetConfig(ctx, config.Set(project), cfghook(ctx), false)
		if _, ok := configs[realms.InternalProject]; ok {
			return fmt.Errorf("unexpected LUCI Project: %s", realms.InternalProject)
		}
		project = realms.InternalProject
	} else {
		cfg, err = client.GetConfig(ctx, config.ProjectSet(project), cfghook(ctx), false)
	}
	if err != nil {
		return errors.Annotate(err, "failed to fetch realms.cfg for %s", project).Err()
	}
	cfgMutex.Lock()
	configs[project] = cfg
	cfgMutex.Unlock()
	return nil
}

// cfgPath is a helper function to know which cfg, depending on dev or prod env.
func cfgPath(ctx context.Context) string {
	if info.IsDevAppServer(ctx) {
		return RealmsDevCfgPath
	}
	return RealmsCfgPath
}
