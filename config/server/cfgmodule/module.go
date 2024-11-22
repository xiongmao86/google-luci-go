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

package cfgmodule

import (
	"context"
	"flag"
	"fmt"

	"google.golang.org/grpc/credentials"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/proto/config"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/signing"
	"go.chromium.org/luci/server/module"

	"go.chromium.org/luci/config/cfgclient"
	"go.chromium.org/luci/config/validation"
	"go.chromium.org/luci/config/vars"
)

// ModuleName can be used to refer to this module when declaring dependencies.
var ModuleName = module.RegisterName("go.chromium.org/luci/config/server/cfgmodule")

// ModuleOptions contain configuration of the LUCI Config server module.
type ModuleOptions struct {
	// ServiceHost is a hostname of a LUCI Config service to use.
	//
	// If given, indicates configs should be fetched from the LUCI Config service.
	// Not compatible with LocalDir.
	ServiceHost string

	// LocalDir is a file system directory to fetch configs from instead of
	// a LUCI Config service.
	//
	// See https://godoc.org/go.chromium.org/luci/config/impl/filesystem for the
	// expected layout of this directory.
	//
	// Useful when running locally in development mode. Not compatible with
	// ServiceHost.
	LocalDir string
}

// Register registers the command line flags.
func (o *ModuleOptions) Register(f *flag.FlagSet) {
	f.StringVar(
		&o.ServiceHost,
		"config-service-host",
		o.ServiceHost,
		`A hostname of a LUCI Config service to use (not compatible with -config-local-dir)`,
	)
	f.StringVar(
		&o.LocalDir,
		"config-local-dir",
		o.LocalDir,
		`A file system directory to fetch configs from (not compatible with -config-service-host)`,
	)
}

// NewModule returns a server module that exposes LUCI Config validation
// endpoints.
//
// Vars is a var set to use to render config set names. If nil, the module uses
// global &vars.Vars. This is usually what you want. During the initialization
// the module registers the following vars there:
//
//	${appid}: value of -cloud-project server flag.
//	${config_service_appid}: app ID of the LUCI Config service.
//
// Rules is a rule set to use for the config validation. If nil, the module uses
// global &validation.Rules. This is usually what you want.
//
// Module's options will be registered in the server's command line flags.
func NewModule(vars *vars.VarSet, rules *validation.RuleSet) module.Module {
	return &serverModule{vars: vars, rules: rules}
}

// NewModuleWithOptions returns a module preconfigured with given options.
//
// When using this function, module's options will not be exposed as command
// line flags.
func NewModuleWithOptions(vars *vars.VarSet, rules *validation.RuleSet, opts *ModuleOptions) module.Module {
	m := &serverModule{vars: vars, rules: rules}
	m.Preconfigure(opts)
	return m
}

// serverModule implements module.Module.
type serverModule struct {
	module.Implementation[ModuleOptions, *ModuleOptions]

	vars  *vars.VarSet
	rules *validation.RuleSet
}

// Name is part of module.Module interface.
func (*serverModule) Name() module.Name {
	return ModuleName
}

// Initialize is part of module.Module interface.
func (m *serverModule) Initialize(ctx context.Context, host module.Host, opts module.HostOptions) (context.Context, error) {
	modOpts := m.Options()

	if m.vars == nil {
		m.vars = &vars.Vars
	}
	if m.rules == nil {
		m.rules = &validation.Rules
	}
	m.registerVars(opts)

	var creds credentials.PerRPCCredentials
	if modOpts.ServiceHost != "" {
		var err error
		creds, err = auth.GetPerRPCCredentials(ctx,
			auth.AsSelf,
			auth.WithIDTokenAudience("https://"+modOpts.ServiceHost),
		)
		if err != nil {
			return nil, errors.Annotate(err, "failed to get credentials to access %s", modOpts.ServiceHost).Err()
		}
	}

	// Instantiate an appropriate client based on options.
	client, err := cfgclient.New(ctx, cfgclient.Options{
		Vars:              m.vars,
		ServiceHost:       modOpts.ServiceHost,
		ConfigsDir:        modOpts.LocalDir,
		PerRPCCredentials: creds,
		UserAgent:         host.UserAgent(),
	})
	if err != nil {
		return nil, err
	}

	// Make it available in the server handlers.
	ctx = cfgclient.Use(ctx, client)

	host.RegisterCleanup(func(ctx context.Context) {
		if err := client.Close(); err != nil {
			logging.Warningf(ctx, "Failed to close the config client: %s", err)
		}
	})

	// Register the prpc `config.Consumer` service that handles configs
	// validation.
	config.RegisterConsumerServer(host, &ConsumerServer{
		Rules: m.rules,
		GetConfigServiceAccountFn: func(ctx context.Context) (string, error) {
			// Grab the expected service account ID of the LUCI Config service we use.
			info, err := m.configServiceInfo(ctx)
			if err != nil {
				return "", err
			}
			return info.ServiceAccountName, nil
		},
	})
	return ctx, nil
}

// configServiceInfo fetches LUCI Config service account name and app ID.
//
// Returns an error if ServiceHost is unset.
func (m *serverModule) configServiceInfo(ctx context.Context) (*signing.ServiceInfo, error) {
	modOpts := m.Options()
	if modOpts.ServiceHost == "" {
		return nil, errors.Reason("-config-service-host is not set").Err()
	}
	return signing.FetchServiceInfoFromLUCIService(ctx, "https://"+modOpts.ServiceHost)
}

// registerVars populates the var set with predefined vars that can be used
// in config patterns.
func (m *serverModule) registerVars(opts module.HostOptions) {
	m.vars.Register("appid", func(context.Context) (string, error) {
		if opts.CloudProject == "" {
			return "", fmt.Errorf("can't resolve ${appid}: -cloud-project is not set")
		}
		return opts.CloudProject, nil
	})
	m.vars.Register("config_service_appid", func(ctx context.Context) (string, error) {
		info, err := m.configServiceInfo(ctx)
		if err != nil {
			return "", errors.Annotate(err, "can't resolve ${config_service_appid}").Err()
		}
		return info.AppID, nil
	})
}
