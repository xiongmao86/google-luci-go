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

package ledcli

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/maruel/subcommands"

	"go.chromium.org/luci/auth"
	bbpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/led/job"
)

func editGitilesCommitCmd(opts cmdBaseOptions) *subcommands.Command {
	return &subcommands.Command{
		UsageLine: "edit-gitiles-commit URL_TO_GITILES_COMMIT",
		ShortDesc: "sets Gitiles Commit properties on this JobDefinition (for experimenting with ci jobs)",
		LongDesc: `This allows you to edit a JobDefinition and associate a Gitiles commit with
it, as if the job was triggered against the commit via CI.

Recognized URL form:
	https://<gitiles_host>/<project>/+/<commit>
`,

		CommandRun: func() subcommands.CommandRun {
			ret := &cmdGitilesCommit{}
			ret.initFlags(opts)
			return ret
		},
	}
}

type cmdGitilesCommit struct {
	cmdBase

	gitilesCommit *bbpb.GitilesCommit
}

func (c *cmdGitilesCommit) initFlags(opts cmdBaseOptions) {
	c.cmdBase.initFlags(opts)
}

func (c *cmdGitilesCommit) jobInput() bool { return true }
func (c *cmdGitilesCommit) positionalRange() (min, max int) { return 1, 1 }

func parseGitilesCommitURL(gitilesCommitURL string) (*bbpb.GitilesCommit, error) {
	p, err := url.Parse(gitilesCommitURL)
	if err != nil {
		return nil, errors.Annotate(err, "URL_TO_GITILES_COMMIT").Err()
	}
	p.Host = strings.ReplaceAll(p.Host, ".git.corp.google.com", ".googlesource.com")

	var toks []string
	if trimPath := strings.Trim(p.Path, "/"); len(trimPath) > 0 {
		toks = strings.Split(trimPath, "/")
	}

	var projectToks []string
	var commitToks []string

	for i, tok := range toks {
		if tok == "+" {
			projectToks, commitToks = toks[:i], toks[i+1:]
			break
		}
	}
	if len(projectToks) == 0 || len(commitToks) == 0 {
		return nil, errors.Reason("Unknown Gitiles Commit URL format: %q", gitilesCommitURL).Err()
	}

	c := &bbpb.GitilesCommit{
		Host:    p.Hostname(),
		Project: strings.Join(projectToks, "/"),
	}
	if len(commitToks) == 1 {
		c.Id = commitToks[0]
	} else {
		ref := strings.Join(commitToks, "/")
		if !strings.HasPrefix(ref, "refs/") {
			return nil, errors.Reason("Commit ref should start with `refs/`: %s", ref).Err()
		}
		c.Ref = ref
	}
	return c, nil
}

func (c *cmdGitilesCommit) validateFlags(ctx context.Context, positionals []string, _ subcommands.Env) (err error) {
	c.gitilesCommit, err = parseGitilesCommitURL(positionals[0])
	return errors.Annotate(err, "invalid URL_TO_GITILES_COMMIT").Err()
}

func (c *cmdGitilesCommit) execute(ctx context.Context, _ *http.Client, _ auth.Options, inJob *job.Definition) (out any, err error) {
	return inJob, inJob.HighLevelEdit(func(je job.HighLevelEditor) {
		je.GitilesCommit(c.gitilesCommit)

		// wipe out all the old properties
		je.Properties(map[string]string{
			"blamelist":            "",
			"buildbucket":          "",
			"issue":                "",
			"patch_gerrit_url":     "",
			"patch_issue":          "",
			"patch_project":        "",
			"patch_ref":            "",
			"patch_repository_url": "",
			"patch_set":            "",
			"patch_storage":        "",
			"patchset":             "",
			"repository":           "",
			"rietveld":             "",
		}, true)
	})
}

func (c *cmdGitilesCommit) Run(a subcommands.Application, args []string, env subcommands.Env) int {
	return c.doContextExecute(a, c, args, env)
}
