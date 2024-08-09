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

// Package servertest contains helpers for running server integration tests.
//
// This package needs a lot more work. It is basically a placeholder now with
// a single test that makes sure OpenTelemetry stuff can start (since it broke
// in production before). The API is not final.
package servertest

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"time"

	"go.chromium.org/luci/auth"
	"go.chromium.org/luci/auth/integration/authtest"
	"go.chromium.org/luci/auth/integration/localauth"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/lucictx"

	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/module"
)

// Settings are parameters for launching a test server.
type Settings struct {
	// Options are base server options.
	//
	// In production they are usually parsed from flags, but here they should
	// be supplied explicitly (unless defaults are not good).
	//
	// Some of the fields will be forcefully overridden to make sure the server
	// behaves well in the test environment. In particular `Prod` will always be
	// false.
	//
	// If nil, some safe defaults will be used.
	Options *server.Options

	// Modules is a list of configured modules to use in the server.
	//
	// Unlike the production server, no flag parsing is done. Modules need to be
	// created using concrete options suitable for the test (i.e. do not use
	// NewModuleFromFlags, since there are no flags).
	Modules []module.Module

	// Init is called during the server initialization before starting it.
	//
	// This is a place where various routes can be registered and extra background
	// activities started.
	Init func(srv *server.Server) error

	// NoFakeAuthContext can be used to **disable** fake authentication context.
	//
	// The authentication context defines how the server grabs authentication
	// tokens when making calls to other services.
	//
	// By default (when NoFakeAuthContext is false), the server is launched in
	// a fake authentication context in which all tokens it gets are fake ones.
	// It means it won't be able to make any real calls to external services.
	//
	// Additionally this fake context makes the server believe it runs in a
	// GCP environment (the server will see there's a GCE metadata server
	// available), even when running on a local workstation.
	//
	// If NoFakeAuthContext is true, the authentication context will not be faked
	// and the test server will inherit whatever service account or user
	// credentials are present in the execution environment or configured via
	// Options.
	NoFakeAuthContext bool
}

// TestServer represents a running server-under-test.
type TestServer struct {
	srv     *server.Server
	tm      *testingModule
	cleanup []func()
}

// RunServer launches a test server and runs it in background.
//
// It initializes the server based on the settings, launches its serving loop in
// a background goroutine and waits for the health check to successfully pass
// before returning.
//
// The caller can then make HTTP or gRPC requests to the server via the loopback
// address in TestServer.
//
// The caller is responsible to shut the server down when done with it via a
// call to Shutdown.
//
// The given context is used as the root context for the server (eventually
// inherited by everything under it). It can be a background context if nothing
// extra is needed.
//
// Note that some server's dependencies (in particular OpenTelemetry) use global
// variables and thus running multiple services in the same process concurrently
// may result in flakiness.
func RunServer(ctx context.Context, settings *Settings) (*TestServer, error) {
	if settings == nil {
		settings = &Settings{}
	}

	var opts server.Options
	if settings.Options != nil {
		opts = *settings.Options
	}

	// This populates some defaults. Unless the test runs on GAE or Cloud Run it
	// should not pick up any extra stuff.
	if _, err := server.OptionsFromEnv(&opts); err != nil {
		return nil, errors.Annotate(err, "populating options").Err()
	}

	// This populates ever more defaults as a side effect. This is basically just
	// like launching the real server with an empty command line.
	var fs flag.FlagSet
	opts.Register(&fs)
	if err := fs.Parse(nil); err != nil {
		return nil, errors.Annotate(err, "initializing flags").Err()
	}

	// Disable prod code paths to avoid hitting real servers as much as possible.
	// Bind to any available ports dynamically to avoid clashing with other tests.
	opts.Prod = false
	opts.CloudProject = "fake-test-project"
	opts.HTTPAddr = "127.0.0.1:0"
	opts.GRPCAddr = "127.0.0.1:0"
	opts.AdminAddr = "-"

	// If running with a fake auth context, make sure it is being picked up.
	if !settings.NoFakeAuthContext {
		opts.ClientAuth = auth.Options{Method: auth.LUCIContextMethod}
	}

	ts := &TestServer{}

	success := false
	defer func() {
		if !success {
			if ts.srv != nil {
				ts.srv.Shutdown()
			}
			ts.doCleanup()
		}
	}()

	// Setup a fake auth context if necessary.
	if !settings.NoFakeAuthContext {
		authSrv := localauth.Server{
			TokenGenerators: map[string]localauth.TokenGenerator{
				"authtest": &authtest.FakeTokenGenerator{Email: "test@example.com"},
			},
			DefaultAccountID: "authtest",
		}
		la, err := authSrv.Start(ctx)
		if err != nil {
			return nil, errors.Annotate(err, "launching localauth.Server").Err()
		}
		ctx = lucictx.SetLocalAuth(ctx, la)
		ts.cleanup = append(ts.cleanup, func() { _ = authSrv.Stop(ctx) })
	}

	// Add a special module that will examine the starting server to get ports.
	ts.tm = &testingModule{}
	modules := make([]module.Module, 0, len(settings.Modules)+1)
	modules = append(modules, settings.Modules...)
	modules = append(modules, ts.tm)

	// This binds the ports and initializes all modules, but doesn't start the
	// server loop yet.
	var err error
	if ts.srv, err = server.New(ctx, opts, modules); err != nil {
		return nil, errors.Annotate(err, "initializing server").Err()
	}
	if !ts.tm.initialized {
		panic("should not be possible: a successful server init initializes all modules")
	}

	// Let the caller code register routes and other stuff. This is the same thing
	// that server.Main is doing.
	if settings.Init != nil {
		if err := settings.Init(ts.srv); err != nil {
			return nil, errors.Annotate(err, "user-supplied init callback").Err()
		}
	}

	// Launch the server and wait until it responds to the health check. Note that
	// the port is already open: our request will just queue up on the listening
	// socket in case the goroutine is slow to start. No extra synchronization is
	// necessary.
	serveDone := make(chan error, 1)
	go func() { serveDone <- ts.srv.Serve() }()

	healthCtx, healthCancel := context.WithTimeout(ctx, time.Minute)
	defer healthCancel()

	healthDone := make(chan error, 1)
	go func() {
		req, err := http.NewRequestWithContext(
			healthCtx,
			"GET",
			fmt.Sprintf("http://%s/healthz", ts.HTTPAddr()),
			nil,
		)
		if err != nil {
			panic(err) // should be impossible
		}
		resp, err := http.DefaultClient.Do(req)
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		if err == nil && resp.StatusCode != 200 {
			err = errors.Reason("health check replied with status %d", resp.StatusCode).Err()
		}
		healthDone <- err
	}()

	// Wait either until the server stops (presumably due to an error) or the
	// health check fails or passes (or times out).
	select {
	case err = <-serveDone:
		if err == nil {
			err = errors.Reason("server unexpectedly exited with no error").Err()
		}
		return nil, errors.Annotate(err, "server failed to start").Err()
	case err = <-healthDone:
		if err != nil {
			// Wait a bit for a "better" error from Serve(), if any.
			select {
			case serveErr := <-serveDone:
				if serveErr == nil {
					serveErr = errors.Reason("server unexpectedly exited with no error").Err()
				}
				return nil, errors.Annotate(serveErr, "server failed to start").Err()
			case <-time.After(30 * time.Second):
				return nil, errors.Annotate(err, "health check error, the server is stuck starting").Err()
			}
		}
	}

	success = true // disarm the defer
	return ts, nil
}

// Shutdown closes the server waiting for it to fully terminate.
func (ts *TestServer) Shutdown() {
	ts.srv.Shutdown()
	ts.doCleanup()
}

// HTTPAddr is "127.0.0.1:<port>" of the server's HTTP port.
func (ts *TestServer) HTTPAddr() string {
	return ts.tm.httpAddr.String()
}

// GRPCAddr is "127.0.0.1:<port>" of the server's gRPC port.
func (ts *TestServer) GRPCAddr() string {
	return ts.tm.grpcAddr.String()
}

// Context is the server's root context with all modules initialized.
func (ts *TestServer) Context() context.Context {
	return ts.srv.Context
}

func (ts *TestServer) doCleanup() {
	for _, cb := range ts.cleanup {
		cb()
	}
}

////////////////////////////////////////////////////////////////////////////////

var testingModuleName = module.RegisterName("go.chromium.org/luci/server/servertest")

// testingModule is a module.Module injected into test server to get access to
// some of the server's API.
type testingModule struct {
	initialized bool
	httpAddr    net.Addr
	grpcAddr    net.Addr
}

func (tm *testingModule) Name() module.Name                 { return testingModuleName }
func (tm *testingModule) Dependencies() []module.Dependency { return nil }

func (tm *testingModule) Initialize(ctx context.Context, host module.Host, opts module.HostOptions) (context.Context, error) {
	tm.initialized = true
	tm.httpAddr = host.HTTPAddr()
	tm.grpcAddr = host.GRPCAddr()
	return ctx, nil
}
