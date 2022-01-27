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
	"fmt"
	"math/rand"
	"strings"

	"go.chromium.org/luci/auth/identity"

	"go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"
	"go.chromium.org/luci/cv/internal/tryjob/buildbucket"
)

const buildbucketHost = "cr-buildbucket.appspot.com"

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

// isMember checks whether the given identity is included in any of the given
// named groups.
func isMember(ctx context.Context, id identity.Identity, groups []string) bool {
	// TODO(crbug/1257922): implement
	return false
}

// getRequestedTryjobs checks the given CLs for footers and tags that request
// specific builders to be included in the tryjobs to require.
func getRequestedTryjobs(ctx context.Context, cls []*run.RunCL) ([]string, error) {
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
// Returns a computationFailure if the any of the regexps is invalid.
func locationMatch(ctx context.Context, locationRegexp, locationRegexpExclude []string, cls []*run.RunCL) (bool, ComputationFailure, error) {
	// TODO(crbug/1257922): implement
	return false, nil, nil
}

// makeBuildbucketDefinition converts a builder name to a minimal Definition.
func makeBuildbucketDefinition(builderName string) (*tryjob.Definition, error) {
	if builderName == "" {
		panic("builderName unexpectedly empty")
	}
	builderID, err := buildbucket.ParseBuilderID(builderName)
	if err != nil {
		return nil, err
	}
	return &tryjob.Definition{
		Backend: &tryjob.Definition_Buildbucket_{
			Buildbucket: &tryjob.Definition_Buildbucket{
				Host:    buildbucketHost,
				Builder: builderID,
			},
		},
	}, nil
}

// makeDefinition creates a tryjob definition for the given builder names and
// reuse flag.
func makeDefinition(builderName, equivalentBuilderName string, disableReuse bool) (*tryjob.Definition, error) {
	definition, err := makeBuildbucketDefinition(builderName)
	if err != nil {
		return nil, err
	}
	definition.DisableReuse = disableReuse
	if equivalentBuilderName != "" {
		definition.EquivalentTo, err = makeBuildbucketDefinition(equivalentBuilderName)
		if err != nil {
			return nil, err
		}
	}
	return definition, nil
}

func isModeAllowed(mode run.Mode, allowedModes []string) bool {
	for _, allowed := range allowedModes {
		if string(mode) == allowed {
			return true
		}
	}
	return false
}

// Compute computes the tryjob requirement to verify the run.
func Compute(ctx context.Context, in Input) (*ComputationResult, error) {
	// Make the random selections (experiment, equivalentBuilder) deterministic
	// but dependent on the trigger time so that recomputing for the same
	// trigger will yield the same result, but triggering repeatedly has a
	// chance to make different slections.
	rand := rand.New(rand.NewSource(int64(in.CLs[0].ID) ^ in.CLs[0].Trigger.Time.Seconds))

	ret := &ComputationResult{Requirement: &tryjob.Requirement{
		RetryConfig: in.ConfigGroup.Content.Verifiers.Tryjob.RetryConfig,
	}}

	explicitlyRequested, err := getRequestedTryjobs(ctx, in.CLs)
	if err != nil {
		return nil, err
	}

	// shouldIncludeExplicitly checks the given builder against the builders
	// explicitly requested by the CLs in the run.
	//
	// It returns true if the builder or its equivalent are named in the list
	// of builders to explicitly include.
	// A potentially surprising behavior is that if the equivalent builder is
	// included but the owner does not have permission to trigger jobs on the
	// builder it's equievalent to, then the inclusion will fail.
	shouldIncludeExplicitly := func(builder *config.Verifiers_Tryjob_Builder) (bool, error) {
		for i, b := range explicitlyRequested {
			if b != builder.Name && (builder.EquivalentTo == nil || b != builder.EquivalentTo.Name) {
				continue
			}
			// Pop the requested builder
			last := len(explicitlyRequested) - 1
			explicitlyRequested[i] = explicitlyRequested[last]
			explicitlyRequested = explicitlyRequested[:last]
			if len(builder.OwnerWhitelistGroup) > 0 && !isMember(ctx, in.RunOwner, builder.OwnerWhitelistGroup) {
				// The requested builder is defined, but the owner is not allowed to include it.
				return false, fmt.Errorf("run owner is not allowed to trigger %q", builder.Name)
			}
			return true, nil
		}
		return false, nil
	}

	for _, builder := range in.ConfigGroup.Content.Verifiers.Tryjob.Builders {
		// CLARIFY: Is it okay to assume that at this point the owner has
		//          permission to skip tryjobs?
		if in.RunOptions.SkipTryjobs && !builder.DisableReuse {
			continue
		}

		// If the builder is triggered by another builder, it does not need to
		// be considered as a required tryjob.
		if builder.TriggeredBy != "" {
			continue
		}

		// CLARIFY: Should we bypass any of the checks below this block if the
		//          builder is explicitly included?
		//          I.e.: Allowed modes, location checks, experiment status, equivalence?
		//
		//          Currently, including a builder that is not IncludableOnly
		//          has no effect.
		includedExplicitly, err := shouldIncludeExplicitly(builder)
		if err != nil {
			return &ComputationResult{ComputationFailure: &computationFailure{err}}, nil
		}

		if builder.IncludableOnly && !includedExplicitly {
			continue
		}

		// CLARIFY: Is it okay to refer to the first CL's trigger mode?
		// The current signature does not pass in the run itself to get its
		// mode.
		if len(builder.ModeAllowlist) > 0 && !isModeAllowed(in.RunMode, builder.ModeAllowlist) {
			continue
		}

		if len(builder.LocationRegexp) > 0 {
			switch matched, failure, err := locationMatch(ctx, builder.LocationRegexp, builder.LocationRegexpExclude, in.CLs); {
			case err != nil:
				return ret, err
			case failure != nil:
				return &ComputationResult{ComputationFailure: failure}, nil
			case !matched:
				continue
			}
		}

		if builder.ExperimentPercentage != 0 && rand.Float32()*100 > builder.ExperimentPercentage {
			continue
		}

		// These two strings will be used to generate the definition.
		triggerBuilder := builder.Name
		equiBuilder := ""

		if builder.EquivalentTo != nil && !in.RunOptions.SkipEquivalentBuilders {
			equiBuilder = builder.EquivalentTo.Name
			if len(builder.EquivalentTo.OwnerWhitelistGroup) == 0 || isMember(ctx, in.RunOwner, []string{builder.EquivalentTo.OwnerWhitelistGroup}) {
				if builder.EquivalentTo.Percentage == 0 || rand.Float32()*100 <= builder.EquivalentTo.Percentage {
					// invert equivalence: trigger equivalent, but accept reusing original too.
					triggerBuilder, equiBuilder = equiBuilder, triggerBuilder
				}
			}
		}

		definition, err := makeDefinition(triggerBuilder, equiBuilder, builder.DisableReuse)
		if err != nil {
			return &ComputationResult{ComputationFailure: &computationFailure{err}}, nil
		}
		ret.Requirement.Definitions = append(ret.Requirement.Definitions, definition)
	}

	if len(explicitlyRequested) > 0 {
		return &ComputationResult{ComputationFailure: &computationFailure{
			// CLARIFY: Is this okay? i.e. It shouldn't leak anything other
			// than the names of the explicitly requested builders.
			fmt.Errorf("at least one of the requested builders is not defined: %s", strings.Join(explicitlyRequested, ", ")),
		}}, nil
	}

	return ret, nil
}

type computationFailure struct {
	error
}

func (cf *computationFailure) Reason() string {
	return cf.Error()
}
