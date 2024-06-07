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

// Package srvcfg contains code to deal with service configs.
package srvcfg

import (
	"context"

	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/config"
	"go.chromium.org/luci/config/server/cfgcache"
	"go.chromium.org/luci/server/auth/service/protocol"

	"go.chromium.org/luci/auth_service/api/configspb"
)

var (
	Allowlists  = new[*configspb.IPAllowlistConfig]("ip_allowlist.cfg")
	Imports     = new[*configspb.GroupImporterConfig]("imports.cfg")
	OAuth       = new[*configspb.OAuthConfig]("oauth.cfg")
	Permissions = new[*configspb.PermissionsConfig]("permissions.cfg")
	Security    = new[*protocol.SecurityConfig]("security.cfg")
	Settings    = new[*configspb.SettingsCfg]("settings.cfg")
)

type CachedConfig[T proto.Message] struct {
	cacheEntry *cfgcache.Entry
}

func new[T proto.Message](path string) *CachedConfig[T] {
	var msg T
	entry := cfgcache.Register(&cfgcache.Entry{
		Path: path,
		Type: msg,
	})
	return &CachedConfig[T]{
		cacheEntry: entry,
	}
}

func (s *CachedConfig[T]) GetWithMetadata(ctx context.Context) (T, *config.Meta, error) {
	meta := &config.Meta{}
	cfg, err := s.cacheEntry.Get(ctx, meta)
	if err != nil {
		var msg T
		return msg, nil, err
	}
	return cfg.(T), meta, nil
}

func (s *CachedConfig[T]) Get(ctx context.Context) (T, error) {
	cfg, _, err := s.GetWithMetadata(ctx)
	return cfg, err
}

func (s *CachedConfig[T]) GetMetadata(ctx context.Context) (*config.Meta, error) {
	_, meta, err := s.GetWithMetadata(ctx)
	return meta, err
}

func (s *CachedConfig[T]) SetConfigWithMetadata(ctx context.Context, cfg T, meta *config.Meta) error {
	return s.cacheEntry.Set(ctx, cfg, meta)
}

func (s *CachedConfig[T]) SetConfig(ctx context.Context, cfg T) error {
	return s.SetConfigWithMetadata(ctx, cfg, &config.Meta{})
}

func (s *CachedConfig[T]) Update(ctx context.Context) (*config.Meta, error) {
	meta := &config.Meta{}
	_, err := s.cacheEntry.Update(ctx, meta)
	if err != nil {
		return nil, err
	}

	return meta, nil
}
