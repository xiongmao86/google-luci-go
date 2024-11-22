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

package buganizer

import (
	"context"
	"flag"

	"go.chromium.org/luci/server/module"
)

// The modes for the buganizer integration client.
// Each mode defines how LUCI Analysis will behave
// with Buganizer.
// `ModeDisable` is the default mode, and ignores Buganizer bugs.
// `ModeProvided` uses the provided Buganizer integration client.
const (
	ModeDisable  = "disable"
	ModeProvided = "provided"
)

// ModuleName can be used to refer to this module when declaring dependencies.
var ModuleName = module.RegisterName("go.chromium.org/luci/analysis/internal/bugs/buganizer")

// ModuleOptions contain configuartion for the Buganizer module.
type ModuleOptions struct {
	// Option for the buganizer management, defaults to `disable`
	// Acceptable values are:
	// `disable` - Indicates that Buganizer integration should not be used.
	// `provided` - Indicates that Buganizer integration should use provided client.
	// `fake` - Indicates that Buganizer integration should use the fake Buganizer implementation.
	BuganizerClientMode string

	// Option that indicates the base subdomain for the Buganizer endpoint.
	// For example: placeholder-issuetracker-c2p, that value will
	// be used by the clients to initiate connections with Buganizer.
	BuganizerEndpointBase string

	// Option for which OAuth scope to use for PerRPC credentials
	// for the Buganizer client to use for authenticating requests.
	// Example: "https://www.googleapis.com/auth/placeholder".
	BuganizerEndpointOAuthScope string

	// The component ID used for creating test issues in Buganizer.
	BuganizerTestComponentId int64

	// The email used by LUCI Analysis to file bugs.
	BuganizerSelfEmail string

	// Whether Buganizer is being used in a test environment.
	BuganizerTestMode bool
}

// Register registers the command line flags.
func (o *ModuleOptions) Register(f *flag.FlagSet) {
	f.StringVar(
		&o.BuganizerClientMode,
		"buganizer-mode",
		o.BuganizerClientMode,
		"The Buganizer integration client mode to use.",
	)
	f.StringVar(
		&o.BuganizerEndpointBase,
		"buganizer-endpoint-base",
		o.BuganizerEndpointBase,
		"The base subdomain for Buganizer endpoint.",
	)

	f.StringVar(
		&o.BuganizerEndpointOAuthScope,
		"buganizer-endpoint-oauth-scope",
		o.BuganizerEndpointOAuthScope,
		"The Buganizer oauth scope to use for authenticating requests.",
	)

	f.Int64Var(
		&o.BuganizerTestComponentId,
		"buganizer-test-component-id",
		o.BuganizerTestComponentId,
		"The Buganizer component to be used for creating test issues.",
	)

	f.StringVar(
		&o.BuganizerSelfEmail,
		"buganizer-self-email",
		o.BuganizerSelfEmail,
		"The email that LUCI Analysis uses to file bugs. Used to distinguish actions taken by LUCI Analysis from user actions.",
	)

	f.BoolVar(
		&o.BuganizerTestMode,
		"buganizer-test-mode",
		o.BuganizerTestMode,
		"Indicates whether Buganizer is used in test mode.",
	)
}

// NewModule returns a server module that sets a context value for Buganizer
// integration mode.
//
// That value can be used to determine how the server will interact
// with Buganizer.
//
// Module's options will be registered in the server's command line flags.
func NewModule() module.Module {
	return &buganizerModule{}
}

// NewModuleWithOptions returns a module preconfigured with given options.
//
// When using this function, module's options will not be exposed as command
// line flags.
func NewModuleWithOptions(opts *ModuleOptions) module.Module {
	m := &buganizerModule{}
	m.Preconfigure(opts)
	return m
}

// buganizerModule implements module.Module.
type buganizerModule struct {
	module.Implementation[ModuleOptions, *ModuleOptions]
}

// Name is part of module.Module interface.
func (*buganizerModule) Name() module.Name {
	return ModuleName
}

// BuganizerClientModeKey the key to get the value for Buganizer integration
// mode from the Context.
var BuganizerClientModeKey = "go.chromium.org/luci/analysis/internal/bugs/buganizer:buganizerMode"

// BuganizerEndpointBaseKey the key to get the value for Buganizer's endpoint
// base subdomain from the Context.
var BuganizerEndpointBaseKey = "go.chromium.org/luci/analysis/internal/bugs/buganizer:buganizerEndpointBase"

// BuganizerEndpointOAuthScopeKey the key to get the value for Buganier OAuth scope
// from the context.
var BuganizerEndpointOAuthScopeKey = "go.chromium.org/luci/analysis/internal/bugs/buganizer:buganizerEndpointOAuthScopeKey"

// BuganizerTestComponentIdKey the context key to get Buganizer test component id.
var BuganizerTestComponentIdKey = "go.chromium.org/luci/analysis/internal/bugs/buganizer:buganizerTestComponentIdKey"

// BuganizerSelfEmailKey the context key to get email that
// LUCI Analysis uses to file bugs in Buganizer.
var BuganizerSelfEmailKey = "go.chromium.org/luci/analysis/internal/bugs/buganizer:luciAnalysisBuganizerEmailKey"

// BuganizerTestModeKey the context key to get whether Buganizer is in test mode.
var BuganizerTestModeKey = "go.chromium.org/luci/analysis/internal/bugs/buganizer:buganizerTestModeKey"

// Initialize is part of module.Module interface.
func (m *buganizerModule) Initialize(ctx context.Context, host module.Host, opts module.HostOptions) (context.Context, error) {
	modOpts := m.Options()
	ctx = context.WithValue(ctx, &BuganizerClientModeKey, modOpts.BuganizerClientMode)
	ctx = context.WithValue(ctx, &BuganizerEndpointBaseKey, modOpts.BuganizerEndpointBase)
	ctx = context.WithValue(ctx, &BuganizerEndpointOAuthScopeKey, modOpts.BuganizerEndpointOAuthScope)
	ctx = context.WithValue(ctx, &BuganizerTestComponentIdKey, modOpts.BuganizerTestComponentId)
	ctx = context.WithValue(ctx, &BuganizerSelfEmailKey, modOpts.BuganizerSelfEmail)
	ctx = context.WithValue(ctx, &BuganizerTestModeKey, modOpts.BuganizerTestMode)
	return ctx, nil
}
