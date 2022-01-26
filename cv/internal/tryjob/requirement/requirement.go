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
	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/clock"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"
)

const buildbucketHost = "cr-buildbucket.appspot.com"

// Input contains all info needed to compute the tryjob requirement.
type Input struct {
	ConfigGroup *prjcfg.ConfigGroup
	RunOwner    identity.Identity
	CLs         []*run.RunCL
	RunOptions  *run.Options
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

func isMember(id identity.Identity, groups []string) bool {
	// TODO(crbug/1257922): implement
	return false
}
func getRequestedTryjobs(ctx context.Context, cls []*run.RunCL) ([]string, ComputationFailure, error) {
	// TODO(crbug/1257922): implement
	return nil, nil, nil
}

func locationMatch(ctx context.Context, locationRegexp, locationRegexpExclude []string, cls []*run.RunCL) (bool, ComputationFailure, error) {
	// TODO(crbug/1257922): implement
	return false, nil, nil
}

func makeBareDefinition(builderName string) (*tryjob.Definition, error) {
	if builderName == "" {
		return nil, nil
	}
	parts := strings.Split(builderName, "/")
	if len(parts) != 3 {
		return nil, fmt.Errorf("builder name %s is not in the expected format", builderName)
	}
	return &tryjob.Definition{
		Backend: &tryjob.Definition_Buildbucket_{
			Buildbucket: &tryjob.Definition_Buildbucket{
				Host: buildbucketHost,
				Builder: &buildbucketpb.BuilderID{
					Project: parts[0],
					Bucket:  parts[1],
					Builder: parts[2],
				},
			},
		},
	}, nil
}

func makeDefinition(builderName, equivalentBuilderName string, disableReuse bool) (*tryjob.Definition, error) {
	definition, err := makeBareDefinition(builderName)
	if err != nil {
		return nil, err
	}
	definition.DisableReuse = disableReuse
	definition.EquivalentTo, err = makeBareDefinition(equivalentBuilderName)
	if err != nil {
		return nil, err
	}
	return definition, nil
}

// CLARIFY: Is there a function somewhere that does this already?
func strInSlice(str string, slice []string) bool {
	for _, item := range slice {
		if str == item {
			return true
		}
	}
	return false
}

// Compute computes the tryjob requirement to verify the run.
func Compute(ctx context.Context, in Input) (*ComputationResult, error) {
	ret := &ComputationResult{Requirement: &tryjob.Requirement{
		RetryConfig:    in.ConfigGroup.Content.Verifiers.Tryjob.RetryConfig,
		LastComputedAt: timestamppb.New(clock.Now(ctx)),
		Version:        1,
	}}

	explicitlyRequested, failure, err := getRequestedTryjobs(ctx, in.CLs)
	switch {
	case err != nil:
		return nil, err
	case failure != nil:
		return &ComputationResult{ComputationFailure: failure}, nil
	}

	shouldIncludeExplicitly := func(builder *config.Verifiers_Tryjob_Builder) bool {
		for i, b := range explicitlyRequested {
			if b != builder.Name {
				continue
			}
			// Pop the requested builder
			last := len(explicitlyRequested) - 1
			explicitlyRequested[i] = explicitlyRequested[last]
			explicitlyRequested = explicitlyRequested[:last]
			if len(builder.OwnerWhitelistGroup) > 0 && !isMember(in.RunOwner, builder.OwnerWhitelistGroup) {
				return false
			}
			return true
		}
		return false
	}

	for _, builder := range in.ConfigGroup.Content.Verifiers.Tryjob.Builders {
		if in.RunOptions.SkipTryjobs && !builder.DisableReuse {
			continue
		}

		// CLARIFY: Should we bypass any of the checks below this block if the builder is explicitly included?
		//          I.e.: Allowed modes, location checks, experiment status, equivalence?
		if builder.IncludableOnly && !shouldIncludeExplicitly(builder) {
			continue
		}

		if len(builder.ModeAllowlist) > 0 && !strInSlice(in.CLs[0].Trigger.Mode, builder.ModeAllowlist) {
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

		triggerBuilder := builder.Name
		reuseBuilder := ""
		if builder.EquivalentTo != nil && !in.RunOptions.SkipEquivalentBuilders {
			// populate equivalence in definition: trigger original, but accept equivalent also.
			reuseBuilder = builder.EquivalentTo.Name
			if len(builder.EquivalentTo.OwnerWhitelistGroup) == 0 || isMember(in.RunOwner, []string{builder.EquivalentTo.OwnerWhitelistGroup}) {
				if builder.EquivalentTo.Percentage == 0 || rand.Float32()*100 <= builder.EquivalentTo.Percentage {
					// invert equivalence: trigger equivalent, but accept reusing original too.
					triggerBuilder, reuseBuilder = reuseBuilder, triggerBuilder
				}
			}
		}

		// append definition to requirement
		definition, err := makeDefinition(triggerBuilder, reuseBuilder, builder.DisableReuse)
		if err != nil {
			return &ComputationResult{ComputationFailure: &computationFailure{err}}, nil
		}
		ret.Requirement.Definitions = append(ret.Requirement.Definitions, definition)
	}
	return ret, nil
}

type computationFailure struct {
	error
}

func (cf *computationFailure) Reason() string {
	return cf.Error()
}
