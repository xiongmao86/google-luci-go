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

package requirement

import (
	"context"
	"crypto"
	"encoding/binary"
	"fmt"
	"math/rand"
	"regexp"
	"sort"
	"strings"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/hardcoded/chromeinfra"

	"go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"
	"go.chromium.org/luci/cv/internal/tryjob/buildbucket"
)

// Input contains all info needed to compute the tryjob requirement.
type Input struct {
	ConfigGroup *prjcfg.ConfigGroup
	RunOwner    identity.Identity
	CLs         []*run.RunCL
	RunOptions  *run.Options
	RunMode     run.Mode
}

// ComputationFailure is what fails the tryjob requirement computation.
type ComputationFailure interface {
	// Reason returns a human-readable string that explains what fails the
	// requirement computation.
	//
	// This will be shown directly to users. Make sure it doesn't leak any
	// information.
	Reason() string
}

// ComputationResult is the result of tryjob requirement computation.
type ComputationResult struct {
	// Requirement is the derived tryjob requirement to verify the Run.
	//
	// Mutually exclusive with `ComputationFailure`.
	Requirement *tryjob.Requirement
	// ComputationFailure is what fails the requirement computation.
	//
	// This is different from the returning error in `Compute` function.
	// This failure is typically caused by invalid directive from users or Project
	// Config (e.g. including a builder that is not defined in Project config via
	// git-footer). It should be reported back to user to decide the next step.
	// On the other hand, the returning error in `Compute` function is typically
	// caused by internal error like remote rpc call failure and should generally
	// be retried upon.
	//
	// Mutually exclusive with `Requirement`.
	ComputationFailure ComputationFailure
}

// OK returns true if successfully computed tryjob requirement.
//
// `ComputationFailure` MUST be present if returns false.
func (r ComputationResult) OK() bool {
	switch {
	case r.ComputationFailure != nil:
		if r.Requirement != nil {
			panic(fmt.Errorf("both Requirement and ComputationFailure are present"))
		}
		return false
	case r.Requirement == nil:
		panic(fmt.Errorf("neither Requirement nor ComputationFailure is present"))
	default:
		return true
	}
}

// allOwnersOnBuilderAllowlist checks whether all the owner emails given belong
// each to at least one of the given allowKLists.
//
// NOTE: if no allowLists are given, the return value defaults to true.
//       This may be unexpected, and has security implications.
//       This behavior is valid in regards to checking whether the owners are
//       allowed to use a certain builder, if no allowList groups are defined,
//       then the expectation is that the action is allowed by default.
func allOwnersOnBuilderAllowlist(ctx context.Context, allOwnerEmails []string, allowLists ...string) (bool, error) {
	switch {
	case len(allOwnerEmails) == 0:
		panic(fmt.Errorf("cannot check membership of nil user"))
	case len(allowLists) == 0:
		return true, nil
	}
	return false, nil
	// TODO(crbug/1257922): implement actual check.
}

type InvalidCQIncludedTryjobs struct {
	value string
}

const canonicalIncludeDirectiveFormat = "project/bucket:builder1,builder2;project2/bucket:builder3"

func (icqit *InvalidCQIncludedTryjobs) Reason() string {
	return fmt.Sprintf("The included tryjob spec %q is invalid. Canonical format is %s", icqit.value, canonicalIncludeDirectiveFormat)
}

// https://chromium.googlesource.com/infra/luci/luci-go/+/HEAD/buildbucket/proto/project_config.proto#220
var builderNameRE = `[a-zA-Z0-9\-_.\(\) ]+`

// Bucket name rules are defined here:
// https://chromium.googlesource.com/infra/luci/luci-go/+/HEAD/buildbucket/proto/project_config.proto#468
// Project name appears to follow the same rules.
var projectBucketRE = `[a-z0-9\-_.]+/[a-z0-9\-_.]+`
var includeLineRegexp = regexp.MustCompile(
	fmt.Sprintf("%s:%s(,%s)*(;%s:%s(,%s)*)*",
		projectBucketRE, builderNameRE, builderNameRE,
		projectBucketRE, builderNameRE, builderNameRE,
	),
)

func parseBuilderStrings(line string) ([]string, ComputationFailure) {
	if !includeLineRegexp.MatchString(line) {
		return nil, &InvalidCQIncludedTryjobs{line}
	}
	var ret []string
	for _, bucketSegment := range strings.Split(line, ";") {
		parts := strings.Split(strings.TrimSpace(bucketSegment), ":")
		projectBucket, builders := parts[0], parts[1]
		for _, builderName := range strings.Split(builders, ",") {
			ret = append(ret, fmt.Sprintf("%s/%s", projectBucket, builderName))
		}
	}
	return ret, nil
}

// getIncludedTryjobs checks the given CLs for footers and tags that request
// specific builders to be included in the tryjobs to require.
func getIncludedTryjobs(cls []*run.RunCL) (stringset.Set, ComputationFailure) {
	ret := make(stringset.Set)
	for _, cl := range cls {
		for _, pair := range cl.Detail.GetMetadata() {
			if pair.GetKey() == "Cq-Include-Trybots" {
				builderStrings, compFail := parseBuilderStrings(pair.GetValue())
				if compFail != nil {
					return nil, compFail
				}
				for _, builderString := range builderStrings {
					ret.Add(builderString)
				}
			}
		}
	}
	return ret, nil
}

// locationMatch checks the list of files affected by the given CLs against the
// given regexes.
//
// First removing from the list the files that match locationRegexpExclude, and
// then matching the remainder against locationRegexp, returning true if
// there's a match.
//
// Note that an empty locationRegexp is treated equivalently to a `.*` value.
//
// Panincs if any regex is invalid.
func locationMatch(ctx context.Context, locationRegexp, locationRegexpExclude []string, cls []*run.RunCL) (bool, error) {
	if len(locationRegexp) == 0 {
		locationRegexp = append(locationRegexp, ".*")
	}

	allFiles := stringset.NewFromSlice(cls[0].Detail.GetGerrit().GetFiles()...)
	for i, cl := range cls {
		if i != 0 {
			allFiles.AddAll(cl.Detail.GetGerrit().Files)
		}
	}
	for _, lre := range locationRegexpExclude {
		re := regexp.MustCompile(fmt.Sprintf("^%s$", lre))
		for f := range allFiles {
			if re.MatchString(f) {
				allFiles.Del(f)
			}
		}
	}
	for _, lri := range locationRegexp {
		re := regexp.MustCompile(fmt.Sprintf("^%s$", lri))
		for f := range allFiles {
			if re.MatchString(f) {
				return true, nil
			}
		}
	}
	return false, nil
}

// makeBuildbucketDefinition converts a builder name to a minimal Definition.
func makeBuildbucketDefinition(builderName string) *tryjob.Definition {
	if builderName == "" {
		panic(fmt.Errorf("builderName unexpectedly empty"))
	}
	builderID, err := buildbucket.ParseBuilderID(builderName)
	if err != nil {
		panic(err)
	}

	return &tryjob.Definition{
		Backend: &tryjob.Definition_Buildbucket_{
			Buildbucket: &tryjob.Definition_Buildbucket{
				Host:    chromeinfra.BuildbucketHost,
				Builder: builderID,
			},
		},
	}
}

// makeDefinition creates a tryjob definition for the given builder names and
// reuse flag.
func makeDefinition(builderName, equivalentBuilderName string, disableReuse bool) *tryjob.Definition {
	definition := makeBuildbucketDefinition(builderName)

	definition.DisableReuse = disableReuse
	if equivalentBuilderName != "" {
		definition.EquivalentTo = makeBuildbucketDefinition(equivalentBuilderName)
	}
	return definition
}

func isModeAllowed(mode run.Mode, allowedModes []string) bool {
	if len(allowedModes) == 0 {
		// If allowedModes is unspecified, a builder is allowed in all modes.
		return true
	}
	for _, allowed := range allowedModes {
		if string(mode) == allowed {
			return true
		}
	}
	return false
}

// makeRands makes `n`` new pseudo-random generators to be used for the tryjob
// requirent computation's random selections (experiment, equivalentBuilder)
//
// The generators are seeded deterministically based on the set of CLs (their
// IDs, specifically) and their trigger times.
// We do it this way so that recomputing the requirement for the same run yields
// the same result, but triggering the same set of CLs subsequent times has a
// chance of generating a different set of random selections.
//
// Also, we make `n` independent generators so that e.g. the addition of an
// experiment during a Run's lifetime does not cause it to change its use of
// equivalent builder upon recomputation.
func makeRands(in Input, n int) []*rand.Rand {
	// Though MD5 is cryptographically broken, it's not being used here for
	// security purposes, and it's faster than SHA.
	h := crypto.MD5.New()
	buf := make([]byte, 8)
	cls := make([]*run.RunCL, 0, len(in.CLs))
	copy(cls, in.CLs)
	sort.Slice(cls, func(i, j int) bool { return cls[i].ID < cls[j].ID })
	var err error
	for _, cl := range cls {
		binary.LittleEndian.PutUint64(buf, uint64(cl.ID))
		_, err = h.Write(buf)
		if err == nil && cl.Trigger != nil {
			binary.LittleEndian.PutUint64(buf, uint64(cl.Trigger.Time.Seconds))
			_, err = h.Write(buf)
		}
		if err != nil {
			panic(err)
		}
	}
	digest := h.Sum(nil)
	// Use the first eight bytes of the digest to seed a new rand, and use such
	// rand's generated values to seed the requested number of generators.
	baseRand := rand.New(rand.NewSource(int64(binary.LittleEndian.Uint64(digest[:8]))))
	ret := make([]*rand.Rand, n)
	for i := range ret {
		ret[i] = rand.New(rand.NewSource(baseRand.Int63()))
	}
	return ret
}

func isPresubmit(builder *config.Verifiers_Tryjob_Builder) bool {
	// TODO(crbug.com/1292195): Implement a different way of deciding that a
	// builder is presubmit.
	return builder.DisableReuse
}

type singleBuilderInclusionResult byte

const (
	skipBuilder singleBuilderInclusionResult = iota
	includeBuilder
	includeEquivalent
)

// shouldInclude decides based on the configuration whether a given builder should
// be skipped in generating the requirement.
func shouldInclude(ctx context.Context, in Input, er *rand.Rand, b *config.Verifiers_Tryjob_Builder, incl stringset.Set, owners []string) (singleBuilderInclusionResult, ComputationFailure, error) {
	switch ps := isPresubmit(b); {
	case in.RunOptions.SkipTryjobs && !ps:
		return skipBuilder, nil, nil
	// TODO(crbug.com/950074): Remove this clause.
	case in.RunOptions.SkipPresubmit && ps:
		return skipBuilder, nil, nil
	}

	// If the builder is triggered by another builder, it does not need to
	// be considered as a required tryjob.
	if b.TriggeredBy != "" {
		return skipBuilder, nil, nil
	}

	if incl.Del(b.Name) {
		allowed, err := allOwnersOnBuilderAllowlist(ctx, owners, b.OwnerWhitelistGroup...)
		switch {
		case err != nil:
			return skipBuilder, nil, err
		case !allowed:
			// The requested builder is defined, but the owner is not allowed to include it.
			return skipBuilder, &UnauthorizedIncludedTryjob{
				User:    fmt.Sprintf("at least one of %q", strings.Join(owners, ", ")),
				Builder: b.Name,
			}, nil
		}
		return includeBuilder, nil, nil
	}

	if b.EquivalentTo != nil && incl.Del(b.EquivalentTo.Name) {
		if b.EquivalentTo.OwnerWhitelistGroup != "" {
			allowed, err := allOwnersOnBuilderAllowlist(ctx, owners, b.EquivalentTo.OwnerWhitelistGroup)
			switch {
			case err != nil:
				return skipBuilder, nil, err
			case !allowed:
				// The requested builder is defined, but the owner is not allowed to include it.
				return skipBuilder, &UnauthorizedIncludedTryjob{
					User:    fmt.Sprintf("at least one of %q", strings.Join(owners, ", ")),
					Builder: b.EquivalentTo.Name,
				}, nil
			}
		}
		return includeEquivalent, nil, nil
	}

	if b.IncludableOnly {
		return skipBuilder, nil, nil
	}

	if !isModeAllowed(in.RunMode, b.ModeAllowlist) {
		return skipBuilder, nil, nil
	}

	switch matched, err := locationMatch(ctx, b.LocationRegexp, b.LocationRegexpExclude, in.CLs); {
	case err != nil:
		return skipBuilder, nil, err
	case !matched:
		return skipBuilder, nil, nil
	}

	if b.ExperimentPercentage != 0 && er.Float32()*100 > b.ExperimentPercentage {
		return skipBuilder, nil, nil
	}
	return includeBuilder, nil, nil
}

// getIncludables computes the set of builders that it is valid to include as
// trybots in a CL.
func getIncludables(builders []*config.Verifiers_Tryjob_Builder) stringset.Set {
	ret := stringset.New(len(builders))
	for _, b := range builders {
		ret.Add(b.Name)
		if b.EquivalentTo != nil {
			ret.Add(b.EquivalentTo.Name)
		}
	}
	return ret
}

// Compute computes the tryjob requirement to verify the run.
func Compute(ctx context.Context, in Input) (*ComputationResult, error) {
	ret := &ComputationResult{Requirement: &tryjob.Requirement{
		RetryConfig: in.ConfigGroup.Content.GetVerifiers().GetTryjob().GetRetryConfig(),
	}}

	explicitlyIncluded, compFail := getIncludedTryjobs(in.CLs)
	if compFail != nil {
		return &ComputationResult{ComputationFailure: compFail}, nil
	}
	includableBuilders := getIncludables(in.ConfigGroup.Content.GetVerifiers().GetTryjob().GetBuilders())
	if undefinedBuilders := explicitlyIncluded.Difference(includableBuilders).ToSlice(); len(undefinedBuilders) > 0 {
		return &ComputationResult{ComputationFailure: &BuilderNotDefined{Builders: undefinedBuilders}}, nil
	}

	var allOwnerEmails []string
	for _, cl := range in.CLs {
		curr := cl.Detail.GetGerrit().GetInfo().GetOwner().GetEmail()
		if curr != "" {
			allOwnerEmails = append(allOwnerEmails, curr)
		}
	}
	rands := makeRands(in, 2)
	experimentRand, equivalentBuilderRand := rands[0], rands[1]
	for _, builder := range in.ConfigGroup.Content.GetVerifiers().GetTryjob().GetBuilders() {
		r, compFail, err := shouldInclude(ctx, in, experimentRand, builder, explicitlyIncluded, allOwnerEmails)
		switch {
		case err != nil:
			return nil, err
		case compFail != nil:
			return &ComputationResult{ComputationFailure: compFail}, nil
		case r == skipBuilder:
			continue
		case r == includeEquivalent:
			// The equivalent builder was explicitly included.
			ret.Requirement.Definitions = append(ret.Requirement.Definitions, makeDefinition(builder.EquivalentTo.Name, "", builder.DisableReuse))
			continue
		}

		triggerBuilder := builder.Name
		equiBuilder := ""
		if builder.EquivalentTo != nil && !in.RunOptions.SkipEquivalentBuilders {
			equiBuilder = builder.EquivalentTo.Name
			switch allowed, err := allOwnersOnBuilderAllowlist(ctx, allOwnerEmails, builder.EquivalentTo.OwnerWhitelistGroup); {
			case err != nil:
				return nil, err
			case allowed:
				if equivalentBuilderRand.Float32()*100 <= builder.EquivalentTo.Percentage {
					// invert equivalence: trigger equivalent, but accept reusing original too.
					triggerBuilder, equiBuilder = equiBuilder, triggerBuilder
				}
			}
		}
		ret.Requirement.Definitions = append(ret.Requirement.Definitions, makeDefinition(triggerBuilder, equiBuilder, builder.DisableReuse))
	}

	return ret, nil
}

// UnauthorizedIncludedTryjob is a computation failure where a user is not allowed to
// trigger a certain builder.
type UnauthorizedIncludedTryjob struct {
	User, Builder string
}

func (uit *UnauthorizedIncludedTryjob) Reason() string {
	return fmt.Sprintf("%s not allowed to trigger %q", uit.User, uit.Builder)
}

// BuilderNotDefined represents a computation failure where builders explicitly
// requested in the Run are not known to CV.
type BuilderNotDefined struct {
	Builders []string
}

func (bnd *BuilderNotDefined) Reason() string {
	return fmt.Sprintf("the following builder(s) is/are not defined: %q", strings.Join(bnd.Builders, ", "))
}
