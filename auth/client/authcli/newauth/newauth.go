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

// Package newauth implements the command for migrating to the new
// auth stack.
package newauth

import "github.com/maruel/subcommands"

var Command = &subcommands.Command{
	UsageLine: "newauth-migrate",
	ShortDesc: "migrate to the new auth stack",
	LongDesc:  "Migration wizard for the new auth stack",
	Advanced:  true,
	CommandRun: func() subcommands.CommandRun {
		return &commandRun{}
	},
}

type commandRun struct {
	subcommands.CommandRunBase
}

func (*commandRun) Run(a subcommands.Application, args []string, env subcommands.Env) int {
	return 1
}
