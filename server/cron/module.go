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

package cron

import (
	"context"
	"flag"
	"strings"

	"go.chromium.org/luci/common/errors"
	luciflag "go.chromium.org/luci/common/flag"
	"go.chromium.org/luci/common/logging"

	"go.chromium.org/luci/server/module"
)

// ModuleName can be used to refer to this module when declaring dependencies.
var ModuleName = module.RegisterName("go.chromium.org/luci/server/cron")

// ModuleOptions contain configuration of the cron server module.
//
// It will be used to initialize Default dispatcher.
type ModuleOptions struct {
	// ServingPrefix is a URL path prefix to serve registered cron handlers from.
	//
	// GETs to a URL under this prefix (regardless which one) will be treated
	// as Cloud Scheduler calls.
	//
	// Must start with "/internal/". Default is "/internal/cron".
	ServingPrefix string

	// AuthorizedCallers is a list of service accounts Cloud Scheduler may use to
	// call cron HTTP endpoints.
	//
	// See https://cloud.google.com/scheduler/docs/http-target-auth for details.
	//
	// Can be empty on Appengine, since there calls are authenticated using
	// "X-Appengine-Cron" header.
	//
	// Default is an empty list.
	AuthorizedCallers []string
}

// Register registers the command line flags.
//
// Mutates `o` by populating defaults.
func (o *ModuleOptions) Register(f *flag.FlagSet) {
	if o.ServingPrefix == "" {
		o.ServingPrefix = "/internal/cron"
	}
	f.StringVar(&o.ServingPrefix, "cron-serving-prefix", o.ServingPrefix,
		`URL prefix to serve registered cron handlers from, must start with '/internal/'.`)
	f.Var(luciflag.StringSlice(&o.AuthorizedCallers), "cron-authorized-caller",
		`Service account email to accept calls from. May be repeated.`)
}

// NewModule returns a server module that sets up a cron dispatcher.
//
// Configures the given dispatcher or the default global one if disp is nil.
//
// Module's options will be registered in the server's command line flags.
func NewModule(disp *Dispatcher) module.Module {
	return &cronModule{disp: disp}
}

// NewModuleWithOptions returns a module preconfigured with given options.
//
// Configures the given dispatcher or the default global one if disp is nil.
//
// When using this function, module's options will not be exposed as command
// line flags.
func NewModuleWithOptions(disp *Dispatcher, opts *ModuleOptions) module.Module {
	m := &cronModule{disp: disp}
	m.Preconfigure(opts)
	return m
}

// cronModule implements module.Module.
type cronModule struct {
	module.Implementation[ModuleOptions, *ModuleOptions]

	disp *Dispatcher
}

// Name is part of module.Module interface.
func (*cronModule) Name() module.Name {
	return ModuleName
}

// Initialize is part of module.Module interface.
func (m *cronModule) Initialize(ctx context.Context, host module.Host, opts module.HostOptions) (context.Context, error) {
	modOpts := m.Options()

	logging.Infof(ctx, "Cron is serving handlers from %q", modOpts.ServingPrefix)
	if !strings.HasPrefix(modOpts.ServingPrefix, "/internal/") {
		return nil, errors.Reason(`-cron-serving-prefix must start with "/internal/", got %q`, modOpts.ServingPrefix).Err()
	}

	if m.disp == nil {
		m.disp = &Default
	}

	m.disp.GAE = opts.Serverless == module.GAE
	m.disp.DisableAuth = !opts.Prod
	m.disp.AuthorizedCallers = modOpts.AuthorizedCallers
	m.disp.InstallCronRoutes(host.Routes(), modOpts.ServingPrefix)

	return ctx, nil
}
