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
	"sort"
	"strings"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/hardcoded/chromeinfra"
	"go.chromium.org/luci/server/auth"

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
	for _, userEmail := range allOwnerEmails {
		id, err := identity.MakeIdentity(fmt.Sprintf("user:%s", userEmail))
		if err != nil {
			return false, err
		}
		switch allowed, err := auth.GetState(ctx).DB().IsMember(ctx, id, allowLists); {
		case err != nil:
			return false, err
		case !allowed:
			return false, nil
		}
	}
	return true, nil

}

// getIncludedTryjobs checks the given CLs for footers and tags that request
// specific builders to be included in the tryjobs to require.
func getIncludedTryjobs(ctx context.Context, cls []*run.RunCL) (stringset.Set, error) {
	// TODO(crbug/1257922): implement
	return nil, nil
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
	// TODO(crbug/1257922): implement
	return true, nil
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

// makeRands makes two new pseudo-random generators to be used for the tryjob
// requirent computation's random selections (experiment, equivalentBuilder)
//
// The generators are seeded deterministically based on the set of CLs (their
// IDs, specifically) and their trigger times.
// We do it this way so that recomputing the requirement for the same run yields
// the same result, but triggering the same set of CLs subsequent times has a
// chance of generating a different set of random selections.
//
// Also, we make two independent generators so that the addition of an
// experiment during a Run's lifetime does not cause it to change its use of
// equivalent builder upon recomputation.
func makeRands(in Input) (*rand.Rand, *rand.Rand) {
	// Though MD5 is cryptographically broken, it's not being used here for
	// security purposes, and it's faster than SHA.
	h := crypto.MD5.New()
	buf := make([]byte, 8)
	cls := in.CLs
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
	// Split the digest in two, use each half to seed a generator.
	seed1 := binary.LittleEndian.Uint64(digest[:8])
	seed2 := binary.LittleEndian.Uint64(digest[8:])
	return rand.New(rand.NewSource(int64(seed1))), rand.New(rand.NewSource(int64(seed2)))
}

func isPresubmit(builder *config.Verifiers_Tryjob_Builder) bool {
	// TODO(crbug.com/1292195): Implement a different way of deciding a that a
	// builder is presubmit.
	return builder.DisableReuse
}

// Compute computes the tryjob requirement to verify the run.
func Compute(ctx context.Context, in Input) (*ComputationResult, error) {
	ret := &ComputationResult{Requirement: &tryjob.Requirement{
		RetryConfig: in.ConfigGroup.Content.Verifiers.Tryjob.RetryConfig,
	}}

	explicitlyRequested, err := getIncludedTryjobs(ctx, in.CLs)
	if err != nil {
		return nil, err
	}

	var allOwnerEmails []string
	for _, cl := range in.CLs {
		curr := cl.Detail.GetGerrit().GetInfo().GetOwner().GetEmail()
		if curr != "" {
			allOwnerEmails = append(allOwnerEmails, curr)
		}
	}
	experimentRand, equivalentBuilderRand := makeRands(in)
	db := &definitionsBuilder{
		EquivalentBuilderRand: equivalentBuilderRand,
		CLOwnersEmails:        allOwnerEmails,
		SkipEquiv:             in.RunOptions.SkipEquivalentBuilders,
	}

	for _, builder := range in.ConfigGroup.Content.Verifiers.Tryjob.Builders {
		switch ps := isPresubmit(builder); {
		case in.RunOptions.SkipTryjobs && !ps:
			continue
		case in.RunOptions.SkipPresubmit && ps:
			continue
		}

		// If the builder is triggered by another builder, it does not need to
		// be considered as a required tryjob.
		if builder.TriggeredBy != "" {
			continue
		}

		switch {
		case explicitlyRequested.Del(builder.Name):
			fallthrough
		case builder.EquivalentTo != nil && explicitlyRequested.Del(builder.EquivalentTo.Name):
			allowed, err := allOwnersOnBuilderAllowlist(ctx, allOwnerEmails, builder.OwnerWhitelistGroup...)
			switch {
			case err != nil:
				return nil, err
			case !allowed:
				// The requested builder is defined, but the owner is not allowed to include it.
				return &ComputationResult{
					ComputationFailure: &NotAllowedToTrigger{
						User:    fmt.Sprintf("at least one of %q", strings.Join(allOwnerEmails, ", ")),
						Builder: builder.Name,
					},
				}, nil
			}
			db.Add(builder)
			continue
		}

		if builder.IncludableOnly {
			continue
		}

		if !isModeAllowed(in.RunMode, builder.ModeAllowlist) {
			continue
		}

		switch matched, err := locationMatch(ctx, builder.LocationRegexp, builder.LocationRegexpExclude, in.CLs); {
		case err != nil:
			return ret, err
		case !matched:
			continue
		}

		if builder.ExperimentPercentage != 0 && experimentRand.Float32()*100 > builder.ExperimentPercentage {
			continue
		}
		db.Add(builder)
	}

	if len(explicitlyRequested) > 0 {
		return &ComputationResult{ComputationFailure: &BuilderNotDefined{
			// CLARIFY: Is this okay? i.e. It shouldn't leak anything other
			// than the names of the explicitly requested builders.
			explicitlyRequested.ToSortedSlice(),
		}}, nil
	}
	switch defs, compFail, err := db.Generate(ctx); {
	case err != nil:
		return nil, err
	case compFail != nil:
		return &ComputationResult{ComputationFailure: compFail}, nil
	default:
		ret.Requirement.Definitions = defs
	}
	return ret, nil
}

type definitionsBuilder struct {
	EquivalentBuilderRand *rand.Rand
	CLOwnersEmails        []string
	SkipEquiv             bool
	builders              []*config.Verifiers_Tryjob_Builder
}

func (db *definitionsBuilder) Add(b *config.Verifiers_Tryjob_Builder) {
	db.builders = append(db.builders, b)
}

func (db *definitionsBuilder) Generate(ctx context.Context) ([]*tryjob.Definition, ComputationFailure, error) {
	ret := make([]*tryjob.Definition, 0, len(db.builders))
	var triggerBuilder, equiBuilder string
	for _, builder := range db.builders {
		triggerBuilder = builder.Name
		equiBuilder = ""

		if builder.EquivalentTo != nil && !db.SkipEquiv {
			equiBuilder = builder.EquivalentTo.Name
			switch allowed, err := allOwnersOnBuilderAllowlist(ctx, db.CLOwnersEmails, builder.EquivalentTo.OwnerWhitelistGroup); {
			case err != nil:
				return nil, nil, err
			case allowed:
				if db.EquivalentBuilderRand.Float32()*100 <= builder.EquivalentTo.Percentage {
					// invert equivalence: trigger equivalent, but accept reusing original too.
					triggerBuilder, equiBuilder = equiBuilder, triggerBuilder
				}
			}
		}
		ret = append(ret, makeDefinition(triggerBuilder, equiBuilder, builder.DisableReuse))
	}
	return ret, nil, nil
}

// NotAllowedToTrigger is a computation failure where a user is not allowed to
// trigger a certain builder.
type NotAllowedToTrigger struct {
	User, Builder string
}

func (natt *NotAllowedToTrigger) Reason() string {
	return fmt.Sprintf("%s not allowed to trigger %q", natt.User, natt.Builder)
}

// BuilderNotDefined represents a computation failure where builders explicitly
// requested in the Run are not known to CV.
type BuilderNotDefined struct {
	Builders []string
}

func (bnd *BuilderNotDefined) Reason() string {
	return fmt.Sprintf("the following builder(s) is/are not defined: %q", strings.Join(bnd.Builders, ", "))
}
