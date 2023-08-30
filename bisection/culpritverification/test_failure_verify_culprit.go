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

// Package culpritverification performs culprit verification for test failures.
package culpritverification

import (
	"context"
	"fmt"

	"go.chromium.org/luci/bisection/model"
	tpb "go.chromium.org/luci/bisection/task/proto"
	"go.chromium.org/luci/bisection/testfailureanalysis/bisection"
	"go.chromium.org/luci/bisection/testfailureanalysis/bisection/chromium"
	"go.chromium.org/luci/bisection/util"
	"go.chromium.org/luci/bisection/util/datastoreutil"
	"go.chromium.org/luci/bisection/util/loggingutil"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/tq"
)

func processTestFailureTask(ctx context.Context, task *tpb.TestFailureCulpritVerificationTask) error {
	analysisID := task.AnalysisId
	loggingutil.SetAnalysisID(ctx, analysisID)
	logging.Infof(ctx, "Processing culprit verification for test failure bisection task")

	// Retrieves analysis from datastore.
	tfa, err := datastoreutil.GetTestFailureAnalysis(ctx, analysisID)
	if err != nil {
		return errors.Annotate(err, "get test failure analysis").Err()
	}

	parentKey, err := datastore.NewKeyEncoded(task.ParentKey)
	if err != nil {
		return errors.Annotate(err, "couldn't decode parent key for suspect").Err()
	}
	// Retrieves suspect.
	suspect, err := datastoreutil.GetSuspect(ctx, task.SuspectId, parentKey)
	if err != nil {
		return errors.Annotate(err, "couldn't get suspect").Err()
	}

	// Get test failure bundle.
	bundle, err := datastoreutil.GetTestFailureBundle(ctx, tfa)
	if err != nil {
		return errors.Annotate(err, "get test failure bundle").Err()
	}
	return verifyTestFailureSuspect(ctx, tfa, suspect, bundle.All())
}

func verifyTestFailureSuspect(ctx context.Context, tfa *model.TestFailureAnalysis, suspect *model.Suspect, tfs []*model.TestFailure) error {
	// Prepare recipe properties.
	extraProperties := chromium.GetExtraProperties(ctx, tfa, tfs)
	extraProperties["should_clobber"] = true
	extraProperties["run_all"] = true

	// TODO(nqmtuan): Pass in the project.
	// For now, hardcode to "chromium", since we only support chromium for test failure.
	builder, err := util.GetTestRerunBuilder("chromium")
	if err != nil {
		return errors.Annotate(err, "get test rerun builder").Err()
	}

	// Trigger rerun for culprit verification.
	suspectBuild, parentBuild, err := VerifySuspectCommit(ctx, builder, suspect, tfa.FailedBuildID, extraProperties, tfa.Priority)
	if err != nil {
		return errors.Annotate(err, "verify suspect commit").Err()
	}
	// Save rerun models.
	options := bisection.CreateRerunModelOptions{
		TestFailureAnalysis: tfa,
		SuspectKey:          datastore.KeyForObj(ctx, suspect),
		TestFailures:        tfs,
		Build:               suspectBuild,
		RerunType:           model.RerunBuildType_CulpritVerification,
	}
	suspectRerun, err := bisection.CreateTestRerunModel(ctx, options)
	if err != nil {
		return errors.Annotate(err, "create test rerun model for suspect rerun").Err()
	}
	options.Build = parentBuild
	parentRerun, err := bisection.CreateTestRerunModel(ctx, options)
	if err != nil {
		return errors.Annotate(err, "create test rerun model for parent rerun").Err()
	}

	// Update suspect.
	return datastore.RunInTransaction(ctx, func(ctx context.Context) error {
		e := datastore.Get(ctx, suspect)
		if e != nil {
			return e
		}
		suspect.VerificationStatus = model.SuspectVerificationStatus_UnderVerification
		suspect.SuspectRerunBuild = datastore.KeyForObj(ctx, suspectRerun)
		suspect.ParentRerunBuild = datastore.KeyForObj(ctx, parentRerun)
		return datastore.Put(ctx, suspect)
	}, nil)
}

func ScheduleTestFailureTask(ctx context.Context, analysisID int64, suspectID int64, parentKey string) error {
	return tq.AddTask(ctx, &tq.Task{
		Payload: &tpb.TestFailureCulpritVerificationTask{
			AnalysisId: analysisID,
			SuspectId:  suspectID,
			ParentKey:  parentKey,
		},
		Title: fmt.Sprintf("test_failure_culprit_verification_%d_%d", analysisID, suspectID),
	})
}
