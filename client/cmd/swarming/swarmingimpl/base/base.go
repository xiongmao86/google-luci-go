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

// Package base is shared functionality used by all Swarming CLI subcommands.
package base

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"net/url"

	rbeclient "github.com/bazelbuild/remote-apis-sdks/go/pkg/client"
	"github.com/maruel/subcommands"

	"go.chromium.org/luci/client/internal/common"
	"go.chromium.org/luci/common/cli"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/lhttp"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/system/signals"

	"go.chromium.org/luci/client/cmd/swarming/swarmingimpl/swarming"
)

// TODO(vadimsh): This is temporary using during the client refactoring to avoid
// moving code too much in a single CL.
var SwarmingFactory func(ctx context.Context, serverURL *url.URL, auth AuthFlags) (swarming.Swarming, error)

// Subcommand is implemented by individual Swarming subcommands.
type Subcommand interface {
	// RegisterFlags registers subcommand flags, if any.
	RegisterFlags(fs *flag.FlagSet)
	// ParseInputs extracts information from flags, CLI args and environ.
	ParseInputs(args []string, env subcommands.Env) error
	// Execute executes the subcommand and returns a JSON-serializable output.
	Execute(ctx context.Context, svc swarming.Swarming, extra Extra) (any, error)
}

// Extra is passed to an executing subcommand and it contains any additional
// context subcommands may need.
type Extra struct {
	// AuthFlags is parsed auth flags, can be used to construct auth clients.
	AuthFlags AuthFlags
	// ServerURL is URL of the swarming host.
	ServerURL *url.URL
	// OutputJSON is path to the file where the results will be stored, if any.
	OutputJSON string
}

// Features customize "standard" behaviors exposed by a subcommand.
//
// If a multiple subcommands use a particular behavior, it is represented by
// a feature.
type Features struct {
	// PositionalArgs indicates how many positional arguments are accepted.
	PositionalArgs int
	// OutputJSON indicates if `-json` flag should be exposed.
	OutputJSON bool
	// MeasureTime if true indicates to measure and log how long the command took.
	MeasureTime bool
}

// AuthFlags is registered in a flag set and creates http.Client and CAS Client.
//
// It encapsulates a way of getting credentials and constructing RPC transport.
// It is constructed by whoever assembles the cli.Application.
type AuthFlags interface {
	// Register registers auth flags to the given flag set.
	Register(f *flag.FlagSet)
	// Parse parses auth flags.
	Parse() error
	// NewHTTPClient creates an authenticating http.Client.
	NewHTTPClient(ctx context.Context) (*http.Client, error)
	// NewRBEClient creates an authenticating RBE Client.
	NewRBEClient(ctx context.Context, addr string, instance string) (*rbeclient.Client, error)
}

// CommandRun creates a CommandRun that runs the given subcommand.
func NewCommandRun(authFlags AuthFlags, impl Subcommand, feats Features) subcommands.CommandRun {
	cr := &commandRun{
		authFlags: authFlags,
		impl:      impl,
		feats:     feats,
	}

	// Register all common flags.
	cr.loggingFlags.Init(&cr.Flags)
	cr.authFlags.Register(&cr.Flags)
	cr.Flags.StringVar(&cr.rawServerURL, "server", "", fmt.Sprintf("If not set defaults to $%s. Required.", swarming.ServerEnvVar))
	cr.Flags.StringVar(&cr.rawServerURL, "S", "", "Alias for -server.")

	// Register optional flags shared by multiple subcommands.
	if feats.OutputJSON {
		cr.Flags.StringVar(&cr.jsonOutput, "json", "", "Path to output JSON results. Implies quiet.")
		// TODO: Alias -json-output.
		// TODO: Alias -dump-json.
	}

	// TODO: Time commands.

	// Register custom flags exposed by the subcommand.
	impl.RegisterFlags(&cr.Flags)

	return cr
}

// commandRun implements the command part of subcommand processing.
//
// It is responsible for registering and parsing flags, setting up the root
// context and calling the subcommand implementation.
type commandRun struct {
	subcommands.CommandRunBase

	// Flags.
	loggingFlags common.Flags // -verbose and -quite
	authFlags    AuthFlags    // e.g. -service-account-json, depends on implementation
	rawServerURL string       // -server
	jsonOutput   string       // -json, only if feats.OutputJSON is true

	// Not flags.
	serverURL *url.URL   // parsed -server
	impl      Subcommand // whatever was passed to NewCommandRun
	feats     Features   // whatever was passed to NewCommandRun
}

// Run is part of subcommands.CommandRun interface.
func (cr *commandRun) Run(app subcommands.Application, args []string, env subcommands.Env) int {
	// Validate was given expected number of positional arguments.
	if cr.feats.PositionalArgs == 0 && len(args) != 0 {
		fmt.Fprintf(app.GetErr(), "%s: unknown args: %s\n", app.GetName(), args)
		return 1
	}
	if cr.feats.PositionalArgs > 0 && len(args) == 0 {
		fmt.Fprintf(app.GetErr(), "%s: expecting %d positional argument(s)\n", app.GetName(), cr.feats.PositionalArgs)
		return 1
	}
	if cr.feats.PositionalArgs > 0 && len(args) != cr.feats.PositionalArgs {
		fmt.Fprintf(app.GetErr(), "%s: expecting %d positional argument(s) by got %d\n", app.GetName(), cr.feats.PositionalArgs, len(args))
		return 1
	}

	// Parse flags, positional arguments and environment variables.
	if err := cr.parseCommonFlags(env); err != nil {
		fmt.Fprintf(app.GetErr(), "%s: %s\n", app.GetName(), err)
		return 1
	}
	if err := cr.impl.ParseInputs(args, env); err != nil {
		fmt.Fprintf(app.GetErr(), "%s: %s\n", app.GetName(), err)
		return 1
	}

	// Prepare the base context with configured logging.
	ctx := cli.GetContext(app, cr, env)
	var level logging.Level
	switch {
	case cr.loggingFlags.Quiet:
		level = logging.Warning
	case cr.loggingFlags.Verbose:
		level = logging.Debug
	default:
		level = logging.Info
	}
	ctx = logging.SetLevel(ctx, level)

	// Terminate everything on Ctrl+C.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer signals.HandleInterrupt(cancel)()

	// Execute the subcommand and store the output.
	if err := cr.execute(ctx); err != nil {
		if ctx.Err() != nil {
			logging.Warningf(ctx, "Canceled via Ctrl+C or SIGTERM!")
		}
		errors.Log(ctx, err)
		return 1
	}

	return 0
}

// parseCommonFlags parses the common flags.
func (cr *commandRun) parseCommonFlags(env subcommands.Env) error {
	if err := cr.loggingFlags.Parse(); err != nil {
		return err
	}
	if err := cr.authFlags.Parse(); err != nil {
		return err
	}

	if cr.feats.OutputJSON {
		// Using -quiet logging requires turning on JSON and turning on JSON output
		// makes logging quiet.
		//
		// TODO(vadimsh): But why?
		if cr.loggingFlags.Quiet && cr.jsonOutput == "" {
			return errors.Reason("specify -json when using -quiet").Err()
		}
		if cr.jsonOutput != "" {
			cr.loggingFlags.Quiet = true
		}
	}

	// Parse and validate Swarming host URL.
	if cr.rawServerURL == "" {
		cr.rawServerURL = env[swarming.ServerEnvVar].Value
	}
	if cr.rawServerURL == "" {
		return errors.Reason("must provide -server or set $%s env var", swarming.ServerEnvVar).Err()
	}
	var err error
	if cr.serverURL, err = lhttp.ParseHostURL(cr.rawServerURL); err != nil {
		return errors.Annotate(err, "invalid -server %q", cr.rawServerURL).Err()
	}

	return nil
}

// exec executes the subcommand and stores the output.
func (cr *commandRun) execute(ctx context.Context) error {
	svc, err := SwarmingFactory(ctx, cr.serverURL, cr.authFlags)
	if err != nil {
		return err
	}

	out, err := cr.impl.Execute(ctx, svc, Extra{
		AuthFlags:  cr.authFlags,
		ServerURL:  cr.serverURL,
		OutputJSON: "", // TODO
	})
	if err != nil {
		return err
	}

	/*
		output, err := json.MarshalIndent(toOutput, "", DefaultIndent)
		if err != nil {
			return err
		}
		_, err = out.Write(append(output, '\n'))

	*/

	/*
		return writeOutput(b.outfile, b.defaultFlags.Quiet, func(out io.Writer) error {
			return b.botTasks(ctx, service, out)
		})

	*/

	/*

		// trigger:

		var output io.Writer
		if c.jsonOutput != "" {
			file, err := os.Create(c.jsonOutput)
			if err != nil {
				return err
			}
			defer file.Close()
			output = file
		} else {
			output = os.Stdout
		}


	*/

	_ = out
	return nil
}
