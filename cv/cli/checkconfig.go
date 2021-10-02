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
	"strconv"
	"strings"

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

func cmdCheckConfig(p Params) *subcommands.Command {
	return &subcommands.Command{
		UsageLine: "check-config [flags] CFG_PATH CL1 [CL2 ...] ",
		ShortDesc: "Match given CL(s) against given config.",
		LongDesc: text.Doc(`
			With a given configuration file, determine the configuration that would apply to the the given CL(s) or Ref(s).

			CFG_PATH must be the the path to a generated "commit-queue.cfg" file, locally available.
			CL1, CL2, ... must be given as a URL to a gerrit CL,
			e.g. "https://chromium-review.googlesource.com/c/infra/luci/luci-go/+/3198992"
		`),
		CommandRun: func() subcommands.CommandRun {
			r := &checkConfigRun{}
			r.authFlags.Register(&r.Flags, p.Auth)
			return r
		},
	}
}

type checkConfigRun struct {
	subcommands.CommandRunBase
	authFlags authcli.Flags

	client  gerritpb.GerritClient
	cfgPath string
	config  *cfgpb.Config
}

func (r *checkConfigRun) Run(a subcommands.Application, args []string, env subcommands.Env) int {
	ctx := cli.GetContext(a, r, env)

	if err := r.validate(ctx, args); err != nil {
		return r.done(err)
	}

	r.cfgPath = args[0]
	if err := r.loadConfig(); err != nil {
		return r.done(err)
	}

	prjCfgGroups := make([]*prjcfg.ConfigGroup, len(r.config.ConfigGroups))
	for i, cg := range r.config.ConfigGroups {
		prjCfgGroups[i] = &prjcfg.ConfigGroup{Content: cg, ID: prjcfg.MakeConfigGroupID(fmt.Sprintf("badfaec%d", i), cg.GetName())}
	}

	matcher := cfgmatcher.LoadMatcherFromConfigGroups(ctx, prjCfgGroups, nil)
	for _, arg := range args[1:] {
		eid, err := changelist.ParseGerritURL(arg)
		if err != nil {
			return r.done(err)
		}

		parts := strings.Split(string(eid), "/")
		host, change := parts[1], parts[2]

		// We use a new client for each CL because their hosts may be different
		if err := r.initClient(ctx, host); err != nil {
			return r.done(err)
		}

		// Previously verified when parsing the CL URL.
		changeInt, _ := strconv.ParseInt(change, 10, 64)
		info, err := r.client.GetChange(ctx, &gerritpb.GetChangeRequest{Number: changeInt})
		if err != nil {
			return r.done(err)
		}

		ids := matcher.Match(host, info.GetProject(), info.GetRef())
		if len(ids) == 0 {
			fmt.Printf("No matches for CL %q\n", arg)
		} else {
			fmt.Printf("Matched config groups for CL %q:\n", arg)
		}
		for _, id := range ids {
			fmt.Printf(" - %s\n", id.Name())
		}
	}
	return r.done(nil)
}

func (r *checkConfigRun) validate(ctx context.Context, args []string) error {
	if len(args) < 2 {
		return errors.Reason("At least 2 arguments are required").Err()
	}
	for i, arg := range args {
		if i == 0 {
			_, err := os.Stat(arg)
			if err != nil {
				return err
			}
		} else {
			_, err := changelist.ParseGerritURL(arg)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *checkConfigRun) loadConfig() error {
	in, err := ioutil.ReadFile(r.cfgPath)
	if err != nil {
		return err
	}
	r.config = &cfgpb.Config{}
	return prototext.Unmarshal(in, r.config)
}

func (r *checkConfigRun) initClient(ctx context.Context, host string) error {
	// Create HTTP Client.
	authOpts, err := r.authFlags.Options()
	if err != nil {
		return err
	}
	c, err := auth.NewAuthenticator(ctx, auth.SilentLogin, authOpts).Client()
	switch {
	case err == auth.ErrLoginRequired:
		return errors.New("Login required: run `luci-cv auth-login`")
	case err != nil:
		return err
	}
	gc, err := gerrit.NewRESTClient(c, host, true)
	if err != nil {
		return err
	}
	r.client = gc
	return nil
}

func (r *checkConfigRun) done(err error) int {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 123
	}
	return 0
}
