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

package cli

import (
	"github.com/maruel/subcommands"

	"go.chromium.org/luci/common/data/text"
)

const rpcUsage = `rpc [flags] SERVICE METHOD`

func cmdCheckConfig(p Params) *subcommands.Command {
	return &subcommands.Command{
		UsageLine: "check-config [flags] CFG_PATH CL1 [CL2 ...] ",
		ShortDesc: "Match given CL(s) against given config.",
		LongDesc: text.Doc(`
			With a given configuration file, determine the configuration that would apply to the the given CL(s).

			CFG_PATH must be the the path to a generated "commit-queue.cfg" file, locally available.
			CL1, CL2, ... must be given in either of the following formats:
			  - A URL to a gerrit CL, e.g.:

			The request message is read from stdin, in JSON format.
			The response is printed to stdout, also in JSON format.
		`),
		Advanced: true,
		CommandRun: func() subcommands.CommandRun {
			r := &rpcRun{}
			r.RegisterGlobalFlags(p)
			r.Flags.BoolVar(&r.includeUpdateToken, "include-update-token", false, "send the request with the current invocation's update token in LUCI_CONTEXT")
			return r
		},
	}
}
