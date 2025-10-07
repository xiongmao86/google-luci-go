
// Copyright 2025 The LUCI Authors.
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
// Package genai provides LLM-powered analysis for compile failure bisection.
package llm
import (
	"context"
	"fmt"
	"strings"
	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"
	"google.golang.org/protobuf/types/known/timestamppb"
	"go.chromium.org/luci/bisection/compilefailureanalysis/compilelog"
	"go.chromium.org/luci/bisection/model"
	pb "go.chromium.org/luci/bisection/proto/v1"
	"go.chromium.org/luci/bisection/util/changelogutil"
)
const (
	promptTemplate = `You are an experienced Software engineer who is looking into the build failures and below are the details.
Failure: %s
Blamelist: %s
Find the culprit CL from the log range which caused the compile failure.
Provide the output with the commit ID and a short justification (less than 20 words) for the failure in the following format:
Commit ID: <commit_id>
Justification: <justification>`
)
// Analyze performs LLM-powered analysis to identify the culprit CL
func Analyze(c context.Context, client Client, cfa *model.CompileFailureAnalysis, regressionRange *pb.RegressionRange, compileLogs *model.CompileLogs) (*model.CompileGenAIAnalysis, error) {
	logging.Infof(c, "Starting GenAI analysis for compile failure")
	// Create the GenAI analysis record
	genaiAnalysis := &model.CompileGenAIAnalysis{
		ParentAnalysis: datastore.KeyForObj(c, cfa),
		StartTime:      clock.Now(c),
	stackTrace, err := prepareStackTrace(compileLogs)
	if err != nil {
		setStatusError(c, genaiAnalysis)
		return genaiAnalysis, errors.Fmt("failed to prepare stack trace: %w", err)
	}
	// Generate prompt from template
	prompt := fmt.Sprintf(promptTemplate, stackTrace, blamelist)
	// Call genai model
	rawResponse, err := client.GenerateContent(c, prompt)
	if err != nil {
		setStatusError(c, genaiAnalysis)
		return genaiAnalysis, errors.Fmt("failed to call GenAI: %w", err)
	}
	// Process the raw string, the commit should be a valid ID to GitlesCommit
	suspectCommitID, justification := processResponse(rawResponse)
	logging.Infof(c, "GenAI analysis identified culprit CL: %s", suspectCommitID)
	// Find the changelog for the suspect commit to extract review info
	var reviewUrl, reviewTitle string
	var suspectCommitTime *timestamppb.Timestamp
	for _, cl := range changelogs {
		if cl.Commit == suspectCommitID {
			if url, err := cl.GetReviewUrl(); err == nil {
				reviewUrl = url
			break
		}
	}
	// Save suspect to datastore
	suspect := &model.Suspect{
		ParentAnalysis: datastore.KeyForObj(c, genaiAnalysis),
		ReviewUrl:      reviewUrl,
		ReviewTitle:    reviewTitle,
		Score:          30, // Default HighConfidence for PriorityCulpritVerification
		Justification:  justification,
		GitilesCommit: buildbucketpb.GitilesCommit{
			Host:    regressionRange.LastPassed.Host,
			Project: regressionRange.LastPassed.Project,
			Ref:     regressionRange.LastPassed.Ref,
			Id:      suspectCommitID,
		},
		VerificationStatus: model.SuspectVerificationStatus_Unverified,
		Type:               model.SuspectType_GenAI,
		AnalysisType:       pb.AnalysisType_COMPILE_FAILURE_ANALYSIS,
		CommitTime:         suspectCommitTime.AsTime(),
					blamelistBuilder.WriteString(fmt.Sprintf("    COPY: %s -> %s\n", diff.OldPath, diff.NewPath))
				}
			}
		}
		blamelistBuilder.WriteString("\n")
	}
	return blamelistBuilder.String(), nil
}
// processResponse processes the raw response from the GenAI model
func processResponse(rawResponse string) (string, string) {
	var commitID, justification string
	lines := strings.Split(rawResponse, "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "Commit ID:") {
			commitID = strings.TrimSpace(strings.TrimPrefix(line, "Commit ID:"))
		} else if strings.HasPrefix(line, "Justification:") {
			justification = strings.TrimSpace(strings.TrimPrefix(line, "Justification:"))
		}
	}
	return commitID, justification
}
// setStatusError sets the analysis status to ERROR and saves it to datastore
func setStatusError(c context.Context, genaiAnalysis *model.CompileGenAIAnalysis) {
	genaiAnalysis.Status = pb.AnalysisStatus_ERROR
	genaiAnalysis.RunStatus = pb.AnalysisRunStatus_ENDED
	genaiAnalysis.EndTime = clock.Now(c)
	datastore.Put(c, genaiAnalysis)
}

