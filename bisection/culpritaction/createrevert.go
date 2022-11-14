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

package culpritaction

import (
	"context"
	"fmt"
	"strings"

	"go.chromium.org/luci/bisection/internal/config"
	"go.chromium.org/luci/bisection/internal/gerrit"
	"go.chromium.org/luci/bisection/model"
	"go.chromium.org/luci/bisection/util/datastoreutil"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/gae/service/info"
)

func createRevert(ctx context.Context, gerritClient *gerrit.Client,
	culpritModel *model.Suspect, culprit *gerritpb.ChangeInfo) (*gerritpb.ChangeInfo, error) {
	// Check if there's an existing revert
	reverts, err := gerritClient.GetReverts(ctx, culprit)
	if err != nil {
		return nil, err
	}

	for _, revert := range reverts {
		switch revert.Status {
		case gerritpb.ChangeStatus_MERGED:
			// there is a merged revert - no further action required
			return nil, nil
		case gerritpb.ChangeStatus_NEW:
			// there is an existing revert, yet to be merged
			return nil, handleExistingRevert(ctx, gerritClient, culpritModel, revert)
		default:
			continue
		}
	}

	// If here, then either there are no existing reverts for the culprit, or
	// they are all abandoned reverts

	// Check if there are other merged changes depending on the culprit
	// before trying to revert it
	hasDep, err := gerritClient.HasDependency(ctx, culprit)
	if err != nil {
		return nil, err
	}
	if hasDep {
		return nil, handleFailedRevertCreation(ctx, gerritClient, culpritModel, culprit,
			"there are merged changes depending on it")
	}

	// Check if revert creation is disabled
	cfg, err := config.Get(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.GerritConfig.CreateRevertSettings.Enabled {
		return nil, handleFailedRevertCreation(ctx, gerritClient, culpritModel, culprit,
			"LUCI Bisection's revert creation has been disabled")
	}

	// Check the daily limit for revert creations has not been reached
	createdCount, err := datastoreutil.CountLatestRevertsCreated(ctx, 24)
	if err != nil {
		return nil, err
	}
	if createdCount >= int64(cfg.GerritConfig.CreateRevertSettings.DailyLimit) {
		return nil, handleFailedRevertCreation(ctx, gerritClient, culpritModel, culprit,
			"LUCI Bisection's daily limit for revert creation has been reached")
	}

	revertDescription, err := generateRevertDescription(ctx, culpritModel, culprit)
	if err != nil {
		return nil, err
	}

	// Create the revert
	revert, err := gerritClient.CreateRevert(ctx, culprit, revertDescription)
	if err != nil {
		return nil, err
	}

	// Update revert details for creation
	culpritModel.RevertURL = fmt.Sprintf("https://%s/c/%s/+/%d",
		gerritClient.Host(ctx), revert.Project, revert.Number)
	culpritModel.IsRevertCreated = true
	culpritModel.RevertCreateTime = clock.Now(ctx)
	err = datastore.Put(ctx, culpritModel)
	if err != nil {
		return nil, errors.Annotate(err,
			"couldn't update suspect revert creation details").Err()
	}

	return revert, nil
}

func handleExistingRevert(ctx context.Context, gerritClient *gerrit.Client,
	culpritModel *model.Suspect, revert *gerritpb.ChangeInfo) error {
	lbOwned, err := gerrit.IsOwnedByLUCIBisection(ctx, revert)
	if err != nil {
		return errors.Annotate(err,
			"failed handling existing revert when finding owner").Err()
	}

	if lbOwned {
		// Revert is owned by LUCI Bisection - no further action required
		return nil
	}

	// Revert is not owned by LUCI Bisection
	lbCommented, err := gerrit.HasLUCIBisectionComment(ctx, revert)
	if err != nil {
		return errors.Annotate(err,
			"failed handling existing revert when checking for pre-existing comment").Err()
	}

	if lbCommented {
		// Revert already has a comment by LUCI Bisection - no further action required
		return nil
	}

	// Revert is not owned by LUCI Bisection and has no supporting comment
	url, err := constructAnalysisURL(ctx, culpritModel)
	if err != nil {
		return err
	}
	_, err = gerritClient.AddComment(ctx, revert,
		fmt.Sprintf("LUCI Bisection has confirmed the target of"+
			" this revert as the culprit of a build failure. See the analysis: %s.", url))
	if err != nil {
		return err
	}

	return nil
}

func handleFailedRevertCreation(ctx context.Context, gerritClient *gerrit.Client,
	culpritModel *model.Suspect, culprit *gerritpb.ChangeInfo, reason string) error {
	lbCommented, err := gerrit.HasLUCIBisectionComment(ctx, culprit)
	if err != nil {
		return errors.Annotate(err,
			"failed handling failed revert creation when checking for pre-existing comment").Err()
	}

	if lbCommented {
		// Revert already has a comment by LUCI Bisection - no further action required
		return nil
	}

	url, err := constructAnalysisURL(ctx, culpritModel)
	if err != nil {
		return err
	}

	message := fmt.Sprintf("LUCI Bisection has identified this"+
		" change as the culprit of a build failure. See the analysis: %s.\n\n"+
		"A revert for this change was not created because %s.", url, reason)

	_, err = gerritClient.AddComment(ctx, culprit, message)
	return err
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

func generateRevertDescription(ctx context.Context, culpritModel *model.Suspect,
	culprit *gerritpb.ChangeInfo) (string, error) {
	paragraphs := []string{}

	if culprit.Subject != "" {
		paragraphs = append(paragraphs,
			fmt.Sprintf("Revert \"%s\"", culprit.Subject))
	} else {
		paragraphs = append(paragraphs,
			fmt.Sprintf("Revert \"%s~%d\"", culprit.Project, culprit.Number))
	}

	paragraphs = append(paragraphs,
		fmt.Sprintf("This reverts commit %s.", culpritModel.GitilesCommit.Id))

	lbDescription := "LUCI Bisection identified this CL as the culprit of a build failure."

	// Add link to LUCI Bisection failure analysis details
	url, err := constructAnalysisURL(ctx, culpritModel)
	if err != nil {
		return "", err
	}
	lbDescription += fmt.Sprintf(" See the analysis: %s.", url)
	paragraphs = append(paragraphs, lbDescription)

	// TODO (aredulla): add link to file bug for LUCI Bisection if it's a
	// false positive

	return strings.Join(paragraphs, "\n\n"), nil
}
