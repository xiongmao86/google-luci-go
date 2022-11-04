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

package cli

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/maruel/subcommands"

	"go.chromium.org/luci/auth"
	"go.chromium.org/luci/auth/client/authcli"
	"go.chromium.org/luci/common/api/gerrit"
	"go.chromium.org/luci/common/cli"
	"go.chromium.org/luci/common/data/text"
	"go.chromium.org/luci/common/errors"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
)

func cmdGetCLStats(p Params) *subcommands.Command {
	return &subcommands.Command{
		UsageLine: "get-cl-stats [flags] HOST QUERY ",
		ShortDesc: "pull stats from gerrit",
		LongDesc: text.Doc(`
			With a given configuration file, validate it, and determine the configuration
			that would apply to the the given CL(s).

			HOST should be a gerrit host like "chromium-review.googlesource.com"
			QUERY should be a string like "repo:infra/infra status:merged" that
			works as a query for CLs in the given gerrit host.
		`),
		CommandRun: func() subcommands.CommandRun {
			r := &getCLStatsRun{}
			r.authFlags.Register(&r.Flags, p.Auth)
			return r
		},
	}
}

type getCLStatsRun struct {
	subcommands.CommandRunBase
	authFlags authcli.Flags
}

type event byte

const (
	ownerTriggeredDryRun event = iota
	setReadyForReview
	setWip
	addedReviewer
	dryRunPassed
	dryRunFailed
	runFailedToStart
	uploadedPatchset
	submitted
	other
)

// The result of one change should communicate:
/*
if the owner triggered CQ+1 while the CL was WIP, and the CL had reviewers
and the dry run passed while the CL was still WIP, did they:
- (review on success) Send the CL for review before uploading another patch
- (non-review on success) Upload another patch (eventually sending for review)
- other (abandon)

*/
type examineChangeResult []event

func trim(s string) string {
	if len(s) > 80 {
		s = s[:80]
	}
	return strings.ReplaceAll(s, "\n", "\\n")
}

func classify(m *gerritpb.ChangeMessageInfo, owner int64) event {
	switch {
	case m.GetAuthor().GetAccountId() == 0:
		fmt.Printf("%s: %s\n", "gerrit system", trim(m.Message))
		return other
	case m.GetAuthor().GetAccountId() == owner:
		switch {
		case strings.HasSuffix(m.Message, " Commit-Queue+1"):
			fmt.Println("----Owner triggered DryRun")
			return ownerTriggeredDryRun
		case strings.Contains(m.Message, "Set Ready For Review"):
			fallthrough
		case strings.Contains(m.Message, "This change is ready for review"):
			fmt.Println("----Owner set ready for review")
			return setReadyForReview
		case strings.Contains(m.Message, "was added as reviewer"):
			fmt.Println("----Owner added reviewer")
			return addedReviewer
		case strings.HasPrefix(m.Message, "Uploaded patch set"):
			fmt.Println("----Owner uploaded patchset")
			return uploadedPatchset
		default:
			fmt.Printf("%s: %s\n", "other-owner", trim(m.Message))
			return other
		}
	case m.GetRealAuthor().GetAccountId() != 0:
		// Probably from CV on behalf of the owner.
		switch {
		case strings.Contains(m.Message, "\n\nThis CL has passed the run"):
			fmt.Println("----CV DryRun passed")
			return dryRunPassed
		case strings.Contains(m.Message, "\n\nThis CL has failed the run"):
			fmt.Println("----CV DryRun failed")
			return dryRunFailed
		case strings.Contains(m.Message, "CQ can't process the CL"):
			fmt.Println("----CV Run did not start")
			return runFailedToStart
		case strings.HasPrefix(m.Message, "Change has been successfully rebased and submitted"):
			fmt.Println("----CV submitted the change")
			return submitted
		default:
			fmt.Printf("OBO %d: %s\n", m.GetRealAuthor().GetAccountId(), trim(m.Message))
			return other
		}
	}
	return other
}

func examine(c *gerritpb.ChangeInfo) examineChangeResult {
	var ret examineChangeResult
	owner := c.GetOwner().GetAccountId()
	for _, m := range c.GetMessages() {
		e := classify(m, owner)
		if e != other {
			ret = append(ret, e)
		}
	}
	isWip := true
	justPassedDryRun := false
	hasReviewers := false
	for _, e := range ret {
		if isWip {
			switch e {
			case addedReviewer:
				hasReviewers = true

			case ownerTriggeredDryRun:
				justPassedDryRun = false

			case dryRunFailed:
				fallthrough
			case runFailedToStart:
				justPassedDryRun = false
			case dryRunPassed:
				justPassedDryRun = true

			case uploadedPatchset:
				if justPassedDryRun && hasReviewers {
					// TODO: record negative result
					return ret
				}
				justPassedDryRun = false

			case setReadyForReview:
				isWip = false
				if justPassedDryRun {
					// TODO: record positive result
					return ret
				}

			case submitted:
				// TODO: record non-result
				return ret

			default:
				// ignore
			}
		} else {
			switch e {
			case setWip:
				isWip = true
			case addedReviewer:
				hasReviewers = true
			default:
			}
		}
	}
	// TODO: record non-result
	return ret
}

func (r *getCLStatsRun) Run(a subcommands.Application, args []string, env subcommands.Env) int {
	ctx := cli.GetContext(a, r, env)

	if err := r.validateArgs(ctx, args); err != nil {
		return r.done(badArgsTag.Apply(err))
	}

	var host, query string
	switch len(args) {
	case 1:
		host = "chromium-review.googlesource.com"
		query = args[0]
	case 2:
		host, query = args[0], args[1]
	default:
		panic(fmt.Errorf("one or two arguments are required"))
	}

	var err error
	c, err := r.newGerritClient(ctx, host)
	if err != nil {
		return r.done(err)
	}

	// TODO: Only print a dot for every change processed
	// TODO: save the result as the following json:
	/*

	   results.json
	   {"host": "<host>",
	    "date": "2022-11-4 16:00:00Z",
	    "query": "-age:90d"
	    "changes": {
	   	"ReviewOnDryRunSuccess": ["123456", ...],
	   	"NotReviewOnDryRunSuccess": ["123478", ...],
	   	"Other": ["123400", ...]
	    }
	   }

	   host/<change>.json
	   {
	   	"status":
	   	"messages": [
	   		{"type": "ownerTriggeredDryRun"},
	   		{"type": "setReadyForReview"},
	   		{"type": "setWip"},
	   		{"type": "addedReviewer"},
	   		{"type": "dryRunPassed"},
	   		{"type": "dryRunFailed"},
	   		{"type": "runFailedToStart"},
	   		{"type": "uploadedPatchset"},
	   		{"type": "submitted"},
	   		{"type": "other", "poster":"12345/OWNER/CV", "content": "..."},
	   	...
	   	]
	   }
	*/
	// TODO: Instead of taking a query, take a host and run for the last 90 days worth of results.
	// TODO: Page over these, and self-throttle to avoid Gerrit doing it for us.
	resp, err := c.ListChanges(ctx, &gerritpb.ListChangesRequest{
		Query:   query,
		Limit:   10,
		Options: []gerritpb.QueryOption{gerritpb.QueryOption_MESSAGES},
	})
	if err != nil {
		return r.done(err)
	}

	var allResults []*examineChangeResult
	for _, c := range resp.GetChanges() {
		switch oneResult := examine(c); {
		case oneResult != nil:
			allResults = append(allResults, &oneResult)
		}
	}
	// TODO: export these results to a file.
	return r.done(err)
}

func (r *getCLStatsRun) validateArgs(ctx context.Context, args []string) error {
	if len(args) > 2 || len(args) < 1 {
		return errors.Reason("One or two arguments are required").Err()
	}
	for i, arg := range args {
		if i == 0 && len(args) == 2 {
			// Ensure CL URLs are valid.
			_, _, err := gerrit.FuzzyParseURL(arg)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *getCLStatsRun) newGerritClient(ctx context.Context, host string) (gerritpb.GerritClient, error) {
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

func (r *getCLStatsRun) done(err error) int {
	if err == nil {
		return 0
	}
	fmt.Fprintln(os.Stderr, err)
	_, badArgs := errors.TagValueIn(badArgsTag.Key, err)
	if badArgs {
		return 2
	}
	return 1
}
