// Copyright 2025 The LUCI Authors.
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

// luci-ssh-helper implements a CLI tool that wraps SSH commands to "inject"
// a LUCI SSH agent to forward security key challenges to the machine running
// this tool (e.g. where a physical security key is plugged in).
package main

import (
	"context"
	"os"

	"github.com/jessevdk/go-flags"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/logging/gologger"
)

// Global options for this tool.
type options struct {
	Mode    string `long:"helper-mode" description:"Operation mode" choice:"ssh-agent-proxy" default:"ssh-agent-proxy"`
	Verbose bool   `long:"helper-verbose" description:"Enable verbose output of this plugin, might mess up SSH terminal"`
}

func main() {
	ctx := gologger.StdConfig.Use(context.Background())
	// By default, only log errors to avoid polluting the SSH terminal.
	ctx = logging.SetLevel(ctx, logging.Error)

	var opts options
	parser := flags.NewParser(&opts, flags.IgnoreUnknown|flags.HelpFlag|flags.PrintErrors)
	parser.Usage = "[--helper-mode=ssh-agent-proxy] [--helper-verbose] <ssh_destination> [ssh_args...]"
	extraArgs, err := parser.Parse()
	if err != nil {
		if flagsErr, ok := err.(*flags.Error); ok && flagsErr.Type == flags.ErrHelp {
			os.Exit(0)
		}
		os.Exit(1)
	}

	if opts.Verbose {
		ctx = logging.SetLevel(ctx, logging.Info)
	}

	logging.Infof(ctx, "Args to passthrough %v", extraArgs)
}
