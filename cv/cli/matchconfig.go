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
	"context"
	"fmt"
	"io/ioutil"
	"os"

	"github.com/maruel/subcommands"

	"google.golang.org/protobuf/encoding/prototext"

	"go.chromium.org/luci/auth"
	"go.chromium.org/luci/auth/client/authcli"
	"go.chromium.org/luci/common/api/gerrit"
	"go.chromium.org/luci/common/cli"
	"go.chromium.org/luci/common/data/text"
	"go.chromium.org/luci/common/errors"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/gerrit/cfgmatcher"
)

func cmdMatchConfig(p Params) *subcommands.Command {
	return &subcommands.Command{
		UsageLine: "match-config [flags] CFG_PATH CL1 [CL2 ...] ",
		ShortDesc: "Match given CL(s) against given config.",
		LongDesc: text.Doc(`
			With a given configuration file, determine the configuration that would apply to the the given CL(s).

			CFG_PATH must be the the path to a generated "commit-queue.cfg" file, must be locally available.
			CL1, CL2, etc. must be given as URLs to Gerrit CLs:
			  e.g. "https://chromium-review.googlesource.com/c/infra/luci/luci-go/+/3198992"
		`),
		CommandRun: func() subcommands.CommandRun {
			r := &matchConfigRun{}
			r.authFlags.Register(&r.Flags, p.Auth)
			return r
		},
	}
}

type matchConfigRun struct {
	subcommands.CommandRunBase
	authFlags authcli.Flags
}

func (r *matchConfigRun) Run(a subcommands.Application, args []string, env subcommands.Env) int {
	ctx := cli.GetContext(a, r, env)

	if err := r.validateArgs(ctx, args); err != nil {
		return r.done(err)
	}

	config, err := r.loadConfig(args[0])
	if err != nil {
		return r.done(err)
	}

	prjCfgGroups := make([]*prjcfg.ConfigGroup, len(config.ConfigGroups))
	for i, cg := range config.ConfigGroups {
		prjCfgGroups[i] = &prjcfg.ConfigGroup{Content: cg, ID: prjcfg.MakeConfigGroupID("", cg.GetName())}
	}

	matcher := cfgmatcher.LoadMatcherFromConfigGroups(ctx, prjCfgGroups, nil)
	clURLs := args[1:]
	for _, clURL := range clURLs {
		eid, err := changelist.ParseGerritURL(clURL)
		if err != nil {
			return r.done(err)
		}

		host, change, _ := eid.ParseGobID()

		// We use a new client for each CL because their hosts may be different.
		client, err := r.newGerritClient(ctx, host)
		if err != nil {
			return r.done(err)
		}

		// Previously verified when parsing the CL URL.
		info, err := client.GetChange(ctx, &gerritpb.GetChangeRequest{Number: change})
		if err != nil {
			return r.done(err)
		}

		ids := matcher.Match(host, info.GetProject(), info.GetRef())
		if len(ids) == 0 {
			fmt.Printf("No matches for CL %q\n", clURL)
			continue
		}
		fmt.Printf("Matched config groups for CL %q:\n", clURL)
		for _, id := range ids {
			fmt.Printf(" - %s\n", id.Name())
		}
	}
	return r.done(nil)
}

func (r *matchConfigRun) validateArgs(ctx context.Context, args []string) error {
	if len(args) < 2 {
		return errors.Reason("At least 2 arguments are required").Err()
	}
	for i, arg := range args {
		if i == 0 {
			// Ensure cfg file exists.
			_, err := os.Stat(arg)
			if err != nil {
				return err
			}
		} else {
			// Ensure CL URLs are valid.
			_, err := changelist.ParseGerritURL(arg)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *matchConfigRun) loadConfig(cfgPath string) (*cfgpb.Config, error) {
	in, err := ioutil.ReadFile(cfgPath)
	if err != nil {
		return nil, err
	}
	ret := &cfgpb.Config{}
	return ret, prototext.Unmarshal(in, ret)
}

func (r *matchConfigRun) newGerritClient(ctx context.Context, host string) (gerritpb.GerritClient, error) {
	authOpts, err := r.authFlags.Options()
	if err != nil {
		return nil, err
	}
	c, err := auth.NewAuthenticator(ctx, auth.SilentLogin, authOpts).Client()
	switch {
	case err == auth.ErrLoginRequired:
		return nil, errors.New("Login required: run `luci-cv auth-login`")
	case err != nil:
		return nil, err
	}
	return gerrit.NewRESTClient(c, host, true)
}

func (r *matchConfigRun) done(err error) int {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 123
	}
	return 0
}
