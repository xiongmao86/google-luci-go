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
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/maruel/subcommands"
	"github.com/montanaflynn/stats"
	"google.golang.org/protobuf/types/known/timestamppb"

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
			Examine the messages in the CLs returned by the given query on the
			given host (defaults to chromium-review.googlesource.com). For each
			CL, determine if the owner triggered a dry run while the change was
			a work in progress and if the dry run succeeded the owner then set
			the CL ready for review (as opposed to continue working on the CL).

			The purpose of this is to decide whether making a successful dry run
			send the WIP CL for review on success would be too surprising a
			change to the current user base given their usage patterns.

			HOST should be a gerrit host like "chromium-review.googlesource.com"
			QUERY should be a string like "repo:infra/infra status:merged" that
			works as a query for CLs in the given gerrit host.
		`),
		CommandRun: func() subcommands.CommandRun {
			r := &getCLStatsRun{}
			r.authFlags.Register(&r.Flags, p.Auth)
			r.Flags.BoolVar(&r.listCLs, "list-cl-numbers", false,
				`If set, indicates that the dumped file should contain the list of
			CL numbers for each category.
			`)
			return r
		},
	}
}

type getCLStatsRun struct {
	subcommands.CommandRunBase
	authFlags authcli.Flags
	listCLs   bool
}

type eventType byte

const (
	ownerTriggeredDryRun eventType = iota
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

type examineChangeResult byte

func trim(s string) string {
	if len(s) > 80 {
		s = s[:80]
	}
	return strings.ReplaceAll(s, "\n", "\\n")
}

func classify(m *gerritpb.ChangeMessageInfo, owner int64) eventType {
	switch {
	case m.GetAuthor().GetAccountId() == 0:
		return other
	case m.GetAuthor().GetAccountId() == owner:
		switch {
		case strings.HasSuffix(m.Message, " Commit-Queue+1"):
			return ownerTriggeredDryRun
		case strings.Contains(m.Message, "Set Ready For Review"):
			fallthrough
		case strings.Contains(m.Message, "This change is ready for review"):
			return setReadyForReview
		case strings.Contains(m.Message, "was added as reviewer"):
			return addedReviewer
		case strings.HasPrefix(m.Message, "Uploaded patch set"):
			return uploadedPatchset
		default:
			return other
		}
	case m.GetRealAuthor().GetAccountId() != 0:
		// Probably from CV on behalf of the owner.
		switch {
		case strings.Contains(m.Message, "\n\nThis CL has passed the run"):
			return dryRunPassed
		case strings.Contains(m.Message, "\n\nThis CL has failed the run"):
			return dryRunFailed
		case strings.Contains(m.Message, "CQ can't process the CL"):
			return runFailedToStart
		case strings.HasPrefix(m.Message, "Change has been successfully rebased and submitted"):
			return submitted
		default:
			return other
		}
	}
	return other
}

type event struct {
	typ eventType
	ts  *timestamppb.Timestamp
}

func examine(c *gerritpb.ChangeInfo) (*state, examineChangeResult) {
	var evs []event
	owner := c.GetOwner().GetAccountId()
	for _, m := range c.GetMessages() {
		e := classify(m, owner)
		if e != other {
			evs = append(evs, event{typ: e, ts: m.GetDate()})
		}
	}
	return checkTransitions(evs)
}

type state struct {
	readyForReview        bool
	passedDryRun          bool
	hasBeenReadyForReview bool
	hasReviewers          bool
	passedLastDryRun      bool
	dryRunInProgress      bool
	lastDRPassInProgress  *timestamppb.Timestamp
	firstSentForReview    *timestamppb.Timestamp
}

const (
	nonResult examineChangeResult = iota
	reviewOnPass
	nonReviewOnPass
	eventualDryRunPassAndReview
)

func (s *state) transition(e event) (final bool, result examineChangeResult) {
	/*
		We are interested in the following four scenarios:
		- reviewOnPass: The owner sent the CL for review after dry run passed
		                while the CL was WIP.
		- reviewOnPass: The onwer did not send the CL for review after dry run
		                passed while the CL was WIP (inferred by detecting a
						patchset upload after such pass).
		- eventualDryRunPassAndReview: Neither `reviewOnPass` nor
		                              `reviewOnPass`, but a dry run passed at
									   some point, and the CL was set ready for
										review at some point.
		- nonResult: all others
	*/
	switch e.typ {
	case addedReviewer:
		s.hasReviewers = true

	case ownerTriggeredDryRun:
		s.dryRunInProgress = true
		s.passedLastDryRun = false

	case dryRunFailed:
		fallthrough
	case runFailedToStart:
		s.dryRunInProgress = false
		s.passedLastDryRun = false
	case dryRunPassed:
		if !s.readyForReview {
			s.lastDRPassInProgress = e.ts
		}
		s.dryRunInProgress = false
		s.passedLastDryRun = true

	case setReadyForReview:
		if !s.hasBeenReadyForReview {
			s.hasBeenReadyForReview = true
			s.firstSentForReview = e.ts
		}
		s.readyForReview = true
		if s.passedLastDryRun {
			return true, reviewOnPass
		}
	case setWip:
		s.readyForReview = false

	case uploadedPatchset:
		if s.passedLastDryRun && s.hasReviewers {
			return true, nonReviewOnPass
		}
		s.passedLastDryRun = false
	case submitted:
		if s.passedDryRun && s.hasBeenReadyForReview {
			return true, eventualDryRunPassAndReview
		}
		return true, nonResult
	default:
	}

	if s.passedDryRun && s.hasBeenReadyForReview {
		return false, eventualDryRunPassAndReview
	}
	return false, nonResult
}

func checkTransitions(evs []event) (*state, examineChangeResult) {
	s := &state{}
	var ret examineChangeResult
	var final bool
	for _, e := range evs {
		final, ret = s.transition(e)
		if final {
			return s, ret
		}
	}
	return s, ret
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

type changeResult struct {
	ChangeNumber int64
	ResultType   examineChangeResult
	DeltaValid   bool
	Delta        time.Duration
}
type resultsFile struct {
	Host, Date, Query string
	changeResults     []changeResult

	ReviewOnPass      []int64
	ReviewOnPassCount int

	NonReviewOnPass      []int64
	NonReviewOnPassCount int

	EventualDryRunPassAndReview      []int64
	EventualDryRunPassAndReviewCount int

	NonResults      []int64
	NonResultsCount int

	DeltaValidCount                                                      int
	DeltaInvalidCount                                                    int
	DeltaMin, DeltaMax, DeltaMean, DeltaMedian, DeltaSD, Delta5, Delta95 time.Duration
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

	f := &resultsFile{
		Host:  host,
		Query: query,
		Date:  time.Now().Format("20060102T150405Z"),
	}
	var offset int64
	for {
		resp, err := c.ListChanges(ctx, &gerritpb.ListChangesRequest{
			Query:   query,
			Limit:   500,
			Options: []gerritpb.QueryOption{gerritpb.QueryOption_MESSAGES},
			Offset:  offset,
		})
		if err != nil {
			fmt.Printf("Fetching results failed with: %s\n", err)
			break
		}

		for _, c := range resp.GetChanges() {
			offset++
			s, xr := examine(c)
			newCR := changeResult{
				ChangeNumber: c.Number,
				ResultType:   xr,
			}
			if s.hasBeenReadyForReview && s.lastDRPassInProgress.IsValid() {
				newCR.DeltaValid = true
				newCR.Delta = s.firstSentForReview.AsTime().UTC().Sub(s.lastDRPassInProgress.AsTime().UTC())
			}
			f.changeResults = append(f.changeResults, newCR)
		}

		if !resp.MoreChanges {
			break
		}

		f.save(false)
		fmt.Println("Sleeping before fetching next page")
		time.Sleep(time.Second)
	}
	f.save(r.listCLs)
	return r.done(err)
}

func (f *resultsFile) countResults() {
	f.ReviewOnPass = nil
	f.NonReviewOnPass = nil
	f.NonResults = nil
	f.DeltaValidCount = 0
	f.DeltaInvalidCount = len(f.changeResults)
	var msDeltas []int64
	for _, cr := range f.changeResults {
		switch cr.ResultType {
		case reviewOnPass:
			f.ReviewOnPass = append(f.ReviewOnPass, cr.ChangeNumber)
		case nonReviewOnPass:
			f.NonReviewOnPass = append(f.NonReviewOnPass, cr.ChangeNumber)
		case eventualDryRunPassAndReview:
			f.EventualDryRunPassAndReview = append(f.EventualDryRunPassAndReview, cr.ChangeNumber)
		default:
			f.NonResults = append(f.NonResults, cr.ChangeNumber)
		}
		if cr.DeltaValid {
			f.DeltaValidCount++
			f.DeltaInvalidCount--
			msDeltas = append(msDeltas, cr.Delta.Milliseconds())
		}
	}
	f.ReviewOnPassCount = len(f.ReviewOnPass)
	f.NonReviewOnPassCount = len(f.NonReviewOnPass)
	f.EventualDryRunPassAndReviewCount = len(f.EventualDryRunPassAndReview)
	f.NonResultsCount = len(f.NonResults)
	f64Data := stats.LoadRawData(msDeltas)
	d, err := stats.Min(f64Data)
	if err != nil {
		panic(err)
	}
	f.DeltaMin = time.Duration(d) * time.Millisecond
	d, err = stats.Max(f64Data)
	if err != nil {
		panic(err)
	}
	f.DeltaMax = time.Duration(d) * time.Millisecond
	d, err = stats.Mean(f64Data)
	if err != nil {
		panic(err)
	}
	f.DeltaMean = time.Duration(d) * time.Millisecond
	d, err = stats.Median(f64Data)
	if err != nil {
		panic(err)
	}
	f.DeltaMedian = time.Duration(d) * time.Millisecond
	d, err = stats.StandardDeviation(f64Data)
	if err != nil {
		panic(err)
	}
	f.DeltaSD = time.Duration(d) * time.Millisecond
	d, err = stats.Percentile(f64Data, 5)
	if err != nil {
		panic(err)
	}
	f.Delta5 = time.Duration(d) * time.Millisecond
	d, err = stats.Percentile(f64Data, 95)
	if err != nil {
		panic(err)
	}
	f.Delta95 = time.Duration(d) * time.Millisecond
}

func (f *resultsFile) save(full bool) {
	f.countResults()
	if !full {
		f.ReviewOnPass, f.NonReviewOnPass, f.NonResults = nil, nil, nil
	}
	var d []byte
	var fh *os.File
	d, err := json.MarshalIndent(f, "", " ")
	if err == nil {
		fh, err = os.Create(fmt.Sprintf("%s-%s.json", f.Host, f.Date))
		defer fh.Close()
		if err == nil {
			var n int
			n, err = fh.Write(d)
			fmt.Printf("Saved %d bytes\n", n)
		}
	} else {
		panic(err)
	}
}
