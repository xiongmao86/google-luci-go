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

package quota

import (
	"context"
	"flag"

	"github.com/gomodule/redigo/redis"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/module"
	"go.chromium.org/luci/server/redisconn"

	"go.chromium.org/luci/server/quota/quotapb"
)

// ModuleName is the globally-unique name for this module.
// Useful for registering this module as a dependency of other modules.
var ModuleName = module.RegisterName("go.chromium.org/luci/server/quota")

// Ensure quotaModule implements server.Module at compile-time.
var _ module.Module = &quotaModule{}

// quotaModule implements module.Module.
type quotaModule struct {
	opts *ModuleOptions
}

// Dependencies returns required and optional dependencies for this module.
// Implements module.Module.
func (*quotaModule) Dependencies() []module.Dependency {
	return []module.Dependency{
		module.RequiredDependency(redisconn.ModuleName),
	}
}

var modOptionsKey = "holds a *ModuleOptions"

func getRedisConn(ctx context.Context) (conn redis.Conn, err error) {
	if conn, err = redisconn.Get(ctx); err != nil {
		err = errors.Annotate(err, "quota: unable to get redis connection").Err()
		return
	}
	mo, _ := ctx.Value(&modOptionsKey).(*ModuleOptions)
	if mo == nil {
		err = errors.New("quota: unable to get ModuleOptions: quota Module not initialized?")
		return
	}
	if mo.RedisDBNumber != 0 {
		if _, err = conn.Do("SELECT", mo.RedisDBNumber); err != nil {
			err = errors.Annotate(err, "quota: unable to switch redis DB").Err()
			return
		}
	}
	return conn, nil
}

// Initialize initializes this module by setting ModuleOptions in the context
// and optionally registering the admin service.
//
// Implements module.Module.
func (m *quotaModule) Initialize(ctx context.Context, host module.Host, opts module.HostOptions) (context.Context, error) {
	if m.opts.AdminServiceReaders != "" || m.opts.AdminServiceWriters != "" {
		quotapb.RegisterQuotaAdminServer(host.ServiceRegistrar(), &quotaAdmin{
			m.opts.AdminServiceReaders,
			m.opts.AdminServiceWriters,
		})
	}

	// make a copy of the ModuleOptions
	mOpts := *m.opts
	ctx = context.WithValue(ctx, &modOptionsKey, &mOpts)
	return ctx, nil
}

// Name returns the module.Name for this module.
// Implements module.Module.
func (*quotaModule) Name() module.Name {
	return ModuleName
}

// ModuleOptions is a set of configuration options for the quota module.
type ModuleOptions struct {
	// AdminServerReaders is a Chrome Infra Auth group authorized to use read-only
	// methods of the quota admin pRPC service. If set, the service will be
	// enabled.
	AdminServiceReaders string

	// AdminServerWriters is a Chrome Infra Auth group authorized to use all
	// methods of the quota admin pRPC service. If set, the service will be
	// enabled.
	AdminServiceWriters string

	// RedisDBNumber allows selecting a specific redis DB to use for quota
	// information.
	//
	// This is useful if you want to store flushable data in DB #0 (e.g. database
	// caches), because you can use the following redis command sequence to flush
	// ONLY a single DB:
	//
	//    SELECT <db>
	//    FLUSHDB
	RedisDBNumber int
}

// Register adds command line flags for these module options to the given
// *flag.FlagSet. Mutates module options by initializing defaults.
func (o *ModuleOptions) Register(f *flag.FlagSet) {
	f.StringVar(&o.AdminServiceReaders, "quota-admin-service-readers", "", "Chrome Infra Auth group authorized to use read-only admin methods.")
	f.StringVar(&o.AdminServiceWriters, "quota-admin-service-writers", "", "Chrome Infra Auth group authorized to use all admin methods.")
	f.IntVar(&o.RedisDBNumber, "quota-redis-db", 0, "Redis DB# to use for quota state.")
}

// NewModule returns a module.Module for the quota library initialized from the
// given *ModuleOptions.
func NewModule(opts *ModuleOptions) module.Module {
	return &quotaModule{
		opts: opts,
	}
}

// NewModuleFromFlags returns a module.Module for the quota library which can be
// initialized from command line flags.
func NewModuleFromFlags() module.Module {
	opts := &ModuleOptions{}
	opts.Register(flag.CommandLine)
	return NewModule(opts)
}
