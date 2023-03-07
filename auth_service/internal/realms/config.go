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

package realms

import (
	"context"
	"math/rand"
	"sync"
	"time"

	"go.chromium.org/luci/auth_service/impl/model"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"

	"go.chromium.org/luci/config"
	"go.chromium.org/luci/config/cfgclient"
	"go.chromium.org/luci/gae/service/info"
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
	Cria    = "services/chrome-infra-auth"
	CriaDev = "services/chrome-infra-auth-dev"
)

func CheckConfigChanges(latest []*RealmsCfgRev, stored []*RealmsCfgRev) {
	convertToMap := func(revs []*RealmsCfgRev) map[string]*RealmsCfgRev {
		out := make(map[string]*RealmsCfgRev, len(revs))
		for _, rev := range revs {
			out[rev.projectId] = rev
		}
		return out
	}

	// latestMap := convertToMap(latest)
	storedMap := convertToMap(stored)

	rand.Seed(time.Now().UnixNano())
	rand.Shuffle(len(latest), func(i, j int) { latest[i], latest[j] = latest[j], latest[i] })

	for _, rev := range latest {
		cur, ok := storedMap[rev.projectId]
		if !ok || cur.configDigest != rev.configDigest {
			// Update realms
		}
	}
}

func UpdateRealms(revs []*RealmsCfgRev) {
	// Use expanded Realms here
}

func GetConfigs(ctx context.Context) ([]*RealmsCfgRev, []*RealmsCfgRev, error) {
	projects, err := cfgclient.ProjectsWithConfig(ctx, "realms.cfg")
	if err != nil {
		return nil, nil, err
	}

	client := cfgclient.Client(ctx)
	latestRevs := make([]*RealmsCfgRev, len(projects)+1)
	wg := sync.WaitGroup{}
	wg.Add(len(projects) + 2)

	latestConfigs := make(map[string]*config.Config, len(projects)+1)
	cfgMutex := sync.RWMutex{}

	ch := make(chan []*model.AuthProjectRealmsMeta)
	self := Cria

	go getStoredConfig(ctx, &wg, ch)

	if info.IsDevAppServer(ctx) {
		self = CriaDev
	}
	go getLatestConfig(ctx, client, self, latestConfigs, &cfgMutex, &wg)

	for _, project := range projects {
		project := project
		go getLatestConfig(ctx, client, project, latestConfigs, &cfgMutex, &wg)
	}

	storedMeta := <-ch
	wg.Wait()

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
		logging.Errorf(ctx, err.Error())
	}

	return latestRevs, storedRevs, nil
}

func getStoredConfig(ctx context.Context, wg *sync.WaitGroup, ch chan<- []*model.AuthProjectRealmsMeta) {
	defer wg.Done()
	fetched, err := model.GetAllAuthProjectRealmsMeta(ctx)
	if err != nil {
		logging.Errorf(ctx, err.Error())
	}
	ch <- fetched
}

func getLatestConfig(ctx context.Context, client config.Interface, project string,
	configs map[string]*config.Config, cfgMutex *sync.RWMutex, wg *sync.WaitGroup) {
	defer wg.Done()
	var cfg *config.Config
	var err error
	if project == Cria || project == CriaDev {
		cfg, err = client.GetConfig(ctx, config.Set(project), cfgPath(ctx), false)
		if _, ok := configs[InternalProject]; ok {
			logging.Errorf(ctx, "unexpected LUCI Project: %s", InternalProject)
		}
		project = InternalProject
	} else {
		cfg, err = client.GetConfig(ctx, config.ProjectSet(project), cfgPath(ctx), false)
	}

	if err != nil {
		logging.Errorf(ctx, errors.Annotate(err, "failed to fetch realms.cfg for %s", project).Err().Error())
	}
	cfgMutex.Lock()
	configs[project] = cfg
	cfgMutex.Unlock()
}

func cfgPath(ctx context.Context) string {
	if info.IsDevAppServer(ctx) {
		return "realms-dev.cfg"
	}
	return "realms.cfg"
}
