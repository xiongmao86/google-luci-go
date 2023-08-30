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

// Package testfailureanalysis handles test failure analysis.
package testfailureanalysis

import (
	"context"

	"go.chromium.org/luci/bisection/model"
	pb "go.chromium.org/luci/bisection/proto/v1"
	"go.chromium.org/luci/bisection/util/datastoreutil"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/datastore"
)

// RecomputeAnalysisStatus updates status of TestFailureAnalysis based on
// the latest data from datastore.
func RecomputeAnalysisStatus(c context.Context, tfa *model.TestFailureAnalysis) error {
	// If there are confirmed culprit.
	if tfa.VerifiedCulpritKey != nil {
		return UpdateAnalysisStatus(c, tfa, pb.AnalysisStatus_FOUND, pb.AnalysisRunStatus_ENDED)
	}

	nsa, err := datastoreutil.GetTestNthSectionForAnalysis(c, tfa)
	if err != nil {
		return errors.Annotate(err, "get test nthsection analysis").Err()
	}

	// No nthsection analysis. It may yet be created, or bisection is not enabled.
	// Either way, we should not do anything to the analysis.
	if nsa == nil {
		return nil
	}

	if nsa.Status != pb.AnalysisStatus_SUSPECTFOUND {
		return UpdateAnalysisStatus(c, tfa, nsa.Status, nsa.RunStatus)
	}

	// If nthsection found a suspect, it's either the culprit verification is running,
	// or we failed to verify (we considered the case that culprit was verified before).
	hasUnfinishedReruns, err := hasUnfinishedVerificationReruns(c, tfa)
	if err != nil {
		return errors.Annotate(err, "has unfinished verification reruns").Err()
	}
	hasUnderVerificationSuspect, err := hasUnderVerificationSuspect(c, tfa)
	if err != nil {
		return errors.Annotate(err, "has under verification suspect").Err()
	}

	if hasUnfinishedReruns || hasUnderVerificationSuspect {
		return UpdateAnalysisStatus(c, tfa, pb.AnalysisStatus_SUSPECTFOUND, pb.AnalysisRunStatus_STARTED)
	}
	return UpdateAnalysisStatus(c, tfa, pb.AnalysisStatus_SUSPECTFOUND, pb.AnalysisRunStatus_ENDED)
}

// UpdateAnalysisStatus updates status of a test failure analysis.
func UpdateAnalysisStatus(ctx context.Context, tfa *model.TestFailureAnalysis, status pb.AnalysisStatus, runStatus pb.AnalysisRunStatus) error {
	return datastore.RunInTransaction(ctx, func(ctx context.Context) error {
		e := datastore.Get(ctx, tfa)
		if e != nil {
			return e
		}

		// If the run has ended or canceled, we don't want to do anything.
		if tfa.RunStatus == pb.AnalysisRunStatus_ENDED || tfa.RunStatus == pb.AnalysisRunStatus_CANCELED {
			return nil
		}

		// All the same, no need to update.
		if tfa.RunStatus == runStatus && tfa.Status == status {
			return nil
		}

		tfa.Status = status
		tfa.RunStatus = runStatus
		if runStatus == pb.AnalysisRunStatus_ENDED || runStatus == pb.AnalysisRunStatus_CANCELED {
			tfa.EndTime = clock.Now(ctx)
		}
		if runStatus == pb.AnalysisRunStatus_STARTED {
			tfa.StartTime = clock.Now(ctx)
		}
		return datastore.Put(ctx, tfa)
	}, nil)
}

func hasUnfinishedVerificationReruns(c context.Context, tfa *model.TestFailureAnalysis) (bool, error) {
	q := datastore.NewQuery("TestSingleRerun").Eq("analysis_key", datastore.KeyForObj(c, tfa)).Eq("status", pb.RerunStatus_RERUN_STATUS_IN_PROGRESS).Eq("rerun_type", model.RerunBuildType_CulpritVerification)
	reruns := []*model.TestSingleRerun{}
	err := datastore.GetAll(c, q, &reruns)
	if err != nil {
		return false, errors.Annotate(err, "get reruns for analysis").Err()
	}
	hasRerun := (len(reruns) > 0)
	return hasRerun, nil
}

func hasUnderVerificationSuspect(c context.Context, tfa *model.TestFailureAnalysis) (bool, error) {
	suspect, err := datastoreutil.GetSuspectForTestAnalysis(c, tfa)
	if err != nil {
		return false, errors.Annotate(err, "get suspect for test analysis").Err()
	}
	if suspect == nil {
		return false, nil
	}
	underVerification := (suspect.VerificationStatus == model.SuspectVerificationStatus_VerificationScheduled || suspect.VerificationStatus == model.SuspectVerificationStatus_Unverified)
	return underVerification, nil
}
