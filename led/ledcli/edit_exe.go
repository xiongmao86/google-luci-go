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

package ledcli

import (
	"context"
	"net/http"

	"github.com/maruel/subcommands"
	"go.chromium.org/luci/auth"
	"go.chromium.org/luci/led/job"
	"go.chromium.org/luci/led/ledcmd"
)

func editExe(opts cmdBaseOptions) *subcommands.Command {
	return &subcommands.Command{
		UsageLine: "edit-exe [transform_program args...]",
		ShortDesc: "Adds an isolated input to the job to be used as the executable.",
		LongDesc: `Downloads the executable CIPD package into a temporary folder,
and then waits for your edits.

If the os or arch is needed to resolve the package (i.e. it contains os, arch or
platform substitutions), then they will be inferred from the os and cpu
dimensions of the build if present. The os and arch can also be provided by the
-os and -arch flags. If either value is required, is not set by the
corresponding flag and cannot be inferred from the dimensions, this operation
will fail.

If you don't specify "transform_program", this will prompt with the location of
the temporary folder, and will wait for you to hit <enter>. You may manually
edit the contents of the folder however you like, and on <enter> the contents
will be isolated and deleted, and the new isolated will be attached to the task.
The executable to run must be put into the "kitchen-checkout" directory of the
isolated.

If "transform_program" and any arguments are specified, it will be run like:

   cd /path/to/isolated/dir && transform_program args...

And there will be no interactive prompt. All stdout/stderr from
transform_program will be redirected to stderr.
`,
		CommandRun: func() subcommands.CommandRun {
			ret := &cmdEditExe{}
			ret.initFlags(opts)
			return ret
		},
	}
}

type cmdEditExe struct {
	cmdBase

	transformProgram []string

	os   string
	arch string
}

func (c *cmdEditExe) initFlags(opts cmdBaseOptions) {
	c.Flags.StringVar(&c.os, "os", "", "Set the os that the executable targets.")
	c.Flags.StringVar(&c.arch, "arch", "", "Set the arch that the executable targets.")

	c.cmdBase.initFlags(opts)
}

func (c *cmdEditExe) jobInput() bool                  { return true }
func (c *cmdEditExe) positionalRange() (min, max int) { return 0, 99999 }

func (c *cmdEditExe) validateFlags(ctx context.Context, positionals []string, env subcommands.Env) error {
	c.transformProgram = positionals
	return nil
}

func (c *cmdEditExe) execute(ctx context.Context, authClient *http.Client, authOpts auth.Options, inJob *job.Definition) (output interface{}, err error) {
	var xform ledcmd.IsolatedTransformer
	if len(c.transformProgram) == 0 {
		xform = ledcmd.PromptIsolatedTransformer()
	} else {
		xform = ledcmd.ProgramIsolatedTransformer(c.transformProgram...)
	}
	return inJob, ledcmd.EditExe(ctx, authClient, authOpts, inJob, c.os, c.arch, xform)
}

func (c *cmdEditExe) Run(a subcommands.Application, args []string, env subcommands.Env) int {
	return c.doContextExecute(a, c, args, env)
}
