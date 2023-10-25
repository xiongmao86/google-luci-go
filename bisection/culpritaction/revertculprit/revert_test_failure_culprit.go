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

// Package revertculprit contains the logic to revert culprits
package revertculprit

import (
	"context"
	"fmt"

	"go.chromium.org/luci/bisection/internal/lucianalysis"
	pb "go.chromium.org/luci/bisection/proto/v1"
	"go.chromium.org/luci/bisection/util/datastoreutil"
	"go.chromium.org/luci/bisection/util/loggingutil"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
)

type AnalysisClient interface {
	ReadLatestVerdict(ctx context.Context, project string, keys []lucianalysis.TestVerdictKey) (map[lucianalysis.TestVerdictKey]lucianalysis.TestVerdictResult, error)
}

func processTestFailureCulpritTask(ctx context.Context, analysisID int64, luciAnalysis AnalysisClient) error {
	ctx = loggingutil.SetAnalysisID(ctx, analysisID)
	logging.Infof(ctx, "Processing test failure culprit action")

	// Get culprit model.
	tfa, err := datastoreutil.GetTestFailureAnalysis(ctx, analysisID)
	if err != nil {
		return errors.Annotate(err, "get test failure analysis").Err()
	}
	culpritKey := tfa.VerifiedCulpritKey
	culpritModel, err := datastoreutil.GetSuspect(ctx, culpritKey.IntID(), culpritKey.Parent())
	if err != nil {
		return errors.Annotate(err, "get suspect").Err()
	}

	// Check if primary test is still failing.
	primaryTestFailure, err := datastoreutil.GetPrimaryTestFailure(ctx, tfa)
	if err != nil {
		return errors.Annotate(err, "get test failure analysis for suspect").Err()
	}
	key := lucianalysis.TestVerdictKey{
		TestID:      primaryTestFailure.TestID,
		VariantHash: primaryTestFailure.VariantHash,
		RefHash:     primaryTestFailure.RefHash,
	}
	keys := []lucianalysis.TestVerdictKey{key}
	resultsMap, err := luciAnalysis.ReadLatestVerdict(ctx, tfa.Project, keys)
	if err != nil {
		return errors.Annotate(err, "read latest verdict").Err()
	}
	verdictResult, ok := resultsMap[key]
	if !ok {
		return fmt.Errorf("couldn't find verdict result for test (%s, %s, %s)", key.TestID, key.VariantHash, key.RefHash)
	}
	// If the latest verdict is not unexpected anymore, do not perform any action.
	if verdictResult.Status == pb.TestVerdictStatus_EXPECTED || verdictResult.Status == pb.TestVerdictStatus_FLAKY {
		saveInactionReason(ctx, culpritModel, pb.CulpritInactionReason_TEST_NO_LONGER_UNEXPECTED)
		return nil
	}

	if err := TakeCulpritAction(ctx, culpritModel); err != nil {
		return errors.Annotate(err, "revert culprit suspect_id %d", culpritModel.Id).Err()
	}
	return nil
}
