// Copyright 2022 The LUCI Authors.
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

// Package culpritaction contains the logic to deal with culprits
package culpritaction

import (
	"context"
	"fmt"

	"go.chromium.org/luci/bisection/internal/config"
	"go.chromium.org/luci/bisection/internal/gerrit"
	"go.chromium.org/luci/bisection/model"

	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/gae/service/info"
)

// RevertHeuristicCulprit attempts to automatically revert a culprit
// identified as a result of a heuristic analysis.
func RevertHeuristicCulprit(ctx context.Context, culpritModel *model.Suspect) error {
	// Check the culprit verification status
	if culpritModel.VerificationStatus != model.SuspectVerificationStatus_ConfirmedCulprit {
		return fmt.Errorf("suspect (commit %s) has verification status %s; must be %s to be reverted",
			culpritModel.GitilesCommit.Id, culpritModel.VerificationStatus,
			model.SuspectVerificationStatus_ConfirmedCulprit)
	}

	// Get config for LUCI Bisection
	cfg, err := config.Get(ctx)
	if err != nil {
		return err
	}

	// Check if Gerrit actions are disabled
	if !cfg.GerritConfig.ActionsEnabled {
		logging.Infof(ctx, "Gerrit actions have been disabled")
		return nil
	}

	// Make Gerrit client
	gerritHost, err := gerrit.GetHost(ctx, culpritModel.ReviewUrl)
	if err != nil {
		logging.Errorf(ctx, err.Error())
		return err
	}
	gerritClient, err := gerrit.NewClient(ctx, gerritHost)
	if err != nil {
		logging.Errorf(ctx, err.Error())
		return err
	}

	// Get the culprit's Gerrit change
	culprit, err := gerritClient.GetChange(ctx,
		culpritModel.GitilesCommit.Project, culpritModel.GitilesCommit.Id)
	if err != nil {
		logging.Errorf(ctx, err.Error())
		return err
	}

	// Create revert
	revert, err := createRevert(ctx, gerritClient, culpritModel, culprit)
	if err != nil {
		logging.Errorf(ctx, err.Error())
		return err
	}
	if revert == nil {
		// no revert was created, so no need to commit it
		return nil
	}

	// Commit revert
	err = commitRevert(ctx, gerritClient, culpritModel, culprit, revert)
	if err != nil {
		logging.Errorf(ctx, err.Error())
		return err
	}

	return nil
}

func constructAnalysisURL(ctx context.Context, culpritModel *model.Suspect) (string, error) {
	// Add link to LUCI Bisection failure analysis details
	if culpritModel.ParentAnalysis != nil {
		analysisKey := culpritModel.ParentAnalysis.Parent()
		analysis := &model.CompileFailureAnalysis{
			Id: analysisKey.IntID(),
		}
		err := datastore.Get(ctx, analysis)
		if err != nil {
			return "", err
		}

		return fmt.Sprintf("https://%s.appspot.com/analysis/b/%d",
			info.AppID(ctx), analysis.FirstFailedBuildId), nil
	}

	return "", fmt.Errorf("culprit %d had no parent analysis", culpritModel.Id)
}
