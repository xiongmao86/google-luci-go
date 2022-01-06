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

	"go.chromium.org/luci/auth/identity"

	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"
)

// Input contains all info needed to compute the tryjob requirement.
type Input struct {
	ConfigGroup *prjcfg.ConfigGroup
	RunOwner    identity.Identity
	CLs         []*run.RunCL
	RunOptions  *run.Options
}

// ComputationError is what fails the tryjob requirement computation.
type ComputationError interface {
	// Reason returns a human-readable string that explains what errors fails the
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
	// Mutually exclusive with `ComputationError`.
	Requirement *tryjob.Requirement
	// ComputationError is what fails the requirement computation
	//
	// Mutually exclusive with `Requirement`.
	ComputationError ComputationError
}

// OK returns true if successfully computed tryjob requirement.
//
// `ComputationError` MUST be present if returns false.
func (r ComputationResult) OK() bool {
	switch {
	case r.ComputationError != nil:
		if r.Requirement != nil {
			panic(fmt.Errorf("both Requirement and ComputationError are present"))
		}
		return false
	case r.Requirement == nil:
		panic(fmt.Errorf("neither Requirement nor ComputationError is present"))
	default:
		return true
	}
}

// Compute computes the tryjob requirement to verify the run.
func Compute(ctx context.Context, in Input) ComputationResult {
	// TODO(crbug/1257922): implement
	return ComputationResult{Requirement: &tryjob.Requirement{}}
}
