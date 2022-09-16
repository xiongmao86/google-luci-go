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

package srvcfg

import (
	"context"

	"go.chromium.org/luci/auth_service/api/configspb"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"

	"go.chromium.org/luci/config"
	"go.chromium.org/luci/config/cfgclient"
	"go.chromium.org/luci/config/server/cfgcache"
	"go.chromium.org/luci/config/validation"

	asvalidation "go.chromium.org/luci/auth_service/internal/configs/validation"
)

var cachedAllowlistCfg = cfgcache.Register(&cfgcache.Entry{
	Path: "ip_allowlist.cfg",
	Type: (*configspb.IPAllowlistConfig)(nil),
})

// Get returns the config stored in context.
func Get(ctx context.Context) (*configspb.IPAllowlistConfig, error) {
	cfg, err := cachedAllowlistCfg.Get(ctx, nil)
	return cfg.(*configspb.IPAllowlistConfig), err
}

// SetConfig installs the cfg into the context ctx.
func SetConfig(ctx context.Context, cfg *configspb.IPAllowlistConfig) error {
	return cachedAllowlistCfg.Set(ctx, cfg, &config.Meta{})
}

// Update fetches the config and puts it into the datastore.
//
// It is then used by all requests that go through Middleware.
func Update(ctx context.Context) error {
	_, err := cachedAllowlistCfg.Update(ctx, nil)
	return err
}

// ValidateAndLog is for Dev purposes only.
// TODO(cjacomet): Remove this code when migrating crons.
func ValidateAndLog(ctx context.Context) error {
	cfgPath := "ip_allowlist.cfg"
	cfgSet := "services/chrome-infra-auth-dev"
	vctx := validation.Context{Context: ctx}
	var raw string
	var fetchedMeta config.Meta
	err := cfgclient.Get(ctx, config.Set(cfgSet), cfgPath, cfgclient.String(&raw), &fetchedMeta)
	if err != nil {
		return errors.Annotate(err, "unable to get config from cfg service").Err()
	}
	asvalidation.ValidateDev(&vctx, cfgSet, cfgPath, []byte(raw))
	logging.Infof(ctx, "ip_allowlist.cfg: %s", raw)
	if vctx.Finalize() != nil {
		logging.Infof(ctx, "errors: %s", vctx.Finalize().Error())
	}
	return nil
}
