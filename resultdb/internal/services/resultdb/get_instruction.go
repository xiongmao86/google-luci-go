// Copyright 2024 The LUCI Authors.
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

package resultdb

import (
	"context"
	"fmt"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/server/span"

	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/permissions"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/resultdb/rdbperms"
)

type ParsedInstructionName struct {
	// Only either StepInstructionName or TestInstructionName present (not both).
	StepInstructionName *ParsedStepInstructionName
	TestInstructionName *ParsedTestInstructionName
}

type ParsedStepInstructionName struct {
	BuildID  int64
	StepName string
	Index    int
}

type ParsedTestInstructionName struct {
	BuildID      int64
	InvocationID string
	TestID       string
	ResultID     string
}

// GetBuildID returns the build ID.
// Assume that either StepInstructionName or TestInstructionName presents.
func (in *ParsedInstructionName) GetBuildID() int64 {
	if in.StepInstructionName != nil {
		return in.StepInstructionName.BuildID
	}
	return in.TestInstructionName.BuildID
}

func validateGetInstructionRequest(req *pb.GetInstructionRequest) (*ParsedInstructionName, error) {
	// Step instruction name
	if pbutil.IsStepInstructionName(req.Name) {
		buildID, stepName, stepIndex, err := pbutil.ParseStepInstructionName(req.Name)
		if err != nil {
			return nil, errors.Annotate(err, "parse step instruction").Err()
		}
		return &ParsedInstructionName{
			StepInstructionName: &ParsedStepInstructionName{
				BuildID:  buildID,
				StepName: stepName,
				Index:    int(stepIndex),
			},
		}, nil
	}
	// Test instruction name
	buildID, invID, testID, resultID, err := pbutil.ParseTestInstructionName(req.Name)
	if err != nil {
		return nil, errors.Annotate(err, "parse step instruction").Err()
	}
	return &ParsedInstructionName{
		TestInstructionName: &ParsedTestInstructionName{
			BuildID:      buildID,
			InvocationID: invID,
			TestID:       testID,
			ResultID:     resultID,
		},
	}, nil
}

func verifyGetInstructionPermission(ctx context.Context, in *ParsedInstructionName) error {
	buildID := in.GetBuildID()
	invID := fmt.Sprintf("build-%d", buildID)
	return permissions.VerifyInvocation(ctx, invocations.ID(invID), rdbperms.PermGetInstruction)
}

// GetInstruction implements pb.ResultDBServer.
func (s *resultDBServer) GetInstruction(ctx context.Context, req *pb.GetInstructionRequest) (*pb.Instruction, error) {
	ctx, cancel := span.ReadOnlyTransaction(ctx)
	defer cancel()

	parsedInstructionName, err := validateGetInstructionRequest(req)
	if err != nil {
		return nil, appstatus.BadRequest(err)
	}

	if err := verifyGetInstructionPermission(ctx, parsedInstructionName); err != nil {
		return nil, err
	}

	instruction, err := getInstruction(ctx, parsedInstructionName)
	if err != nil {
		return nil, errors.Annotate(err, "get instruction").Err()
	}
	return instruction, nil
}

func getInstruction(ctx context.Context, in *ParsedInstructionName) (*pb.Instruction, error) {
	// TODO (nqmtuan): Implement this
	return nil, nil
}
