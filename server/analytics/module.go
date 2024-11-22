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

package analytics

import (
	"context"
	"flag"
	"html/template"

	"go.chromium.org/luci/common/errors"

	"go.chromium.org/luci/server/module"
)

// ModuleName can be used to refer to this module when declaring dependencies.
var ModuleName = module.RegisterName("go.chromium.org/luci/server/analytics")

// ModuleOptions contain configuration of the analytics server module.
type ModuleOptions struct {
	// Google Analytics measurement ID to use like "G-XXXXXX".
	//
	// Default is empty, meaning Google analytics integration is disabled.
	AnalyticsID string
}

// Register registers the command line flags.
func (o *ModuleOptions) Register(f *flag.FlagSet) {
	f.StringVar(
		&o.AnalyticsID,
		"analytics-id",
		o.AnalyticsID,
		`Google analytics measurement ID in "G-XXXXXX" format.`,
	)
}

// NewModule returns a server module allows to configure Google Analytics ID.
//
// Module's options will be registered in the server's command line flags.
func NewModule() module.Module {
	return &analyticsModule{}
}

// NewModuleWithOptions returns a module preconfigured with given options.
//
// When using this function, module's options will not be exposed as command
// line flags.
func NewModuleWithOptions(opts *ModuleOptions) module.Module {
	m := &analyticsModule{}
	m.Preconfigure(opts)
	return m
}

// analyticsModule implements module.Module.
type analyticsModule struct {
	module.Implementation[ModuleOptions, *ModuleOptions]
}

// Name is part of module.Module interface.
func (*analyticsModule) Name() module.Name {
	return ModuleName
}

var ctxKey = "go.chromium.org/luci/server/analytics/ctxKey"

// Initialize is part of module.Module interface.
func (m *analyticsModule) Initialize(ctx context.Context, host module.Host, opts module.HostOptions) (context.Context, error) {
	modOpts := m.Options()
	switch {
	case modOpts.AnalyticsID == "":
		return ctx, nil
	case rGA4Allowed.MatchString(modOpts.AnalyticsID):
		return context.WithValue(ctx, &ctxKey, makeGTagSnippet(modOpts.AnalyticsID)), nil
	default:
		return ctx, errors.Reason("given --analytics-id %q is not a measurement ID (like G-XXXXXX)", modOpts.AnalyticsID).Err()
	}
}

// Snippet returns the analytics snippet to be inserted into the page's source as is.
//
// Depending on the kind of the AnalyticsID configured (see module's Options):
//
//   - format G-XXXXXX-YY
//     documented at https://developers.google.com/analytics/devguides/collection/gtagjs#install_the_global_site_tag
//     will embed loading of "gtag.js"
//
// If the AnalyticsID isn't configured, this will return an empty template
// so that it's safe to insert its return value into a page's source regardless.
func Snippet(ctx context.Context) template.HTML {
	v, _ := ctx.Value(&ctxKey).(template.HTML)
	return v
}
