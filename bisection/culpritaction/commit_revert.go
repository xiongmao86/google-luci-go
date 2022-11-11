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
	"time"

	"go.chromium.org/luci/bisection/internal/config"
	"go.chromium.org/luci/bisection/internal/gerrit"
	"go.chromium.org/luci/bisection/model"
	"go.chromium.org/luci/bisection/util/datastoreutil"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
	"go.chromium.org/luci/gae/service/datastore"
)

const (
	// TODO (aredulla): include link to the LUCI Bisection failure analysis in review comments
	FAILED_COMMIT_REVERT_MESSAGE_TEMPLATE = `LUCI Bisection could not automatically
 submit this revert because %s.`
	COMMIT_REVERT_MESSAGE = `LUCI Bisection is automatically submitting this revert.`
)

func commitRevert(ctx context.Context, gerritClient *gerrit.Client,
	culpritModel *model.Suspect, culprit *gerritpb.ChangeInfo,
	revert *gerritpb.ChangeInfo) error {
	cfg, err := config.Get(ctx)
	if err != nil {
		return err
	}

	// Check if the culprit was committed recently
	maxAge := time.Duration(cfg.GerritConfig.MaxRevertibleCulpritAge) * time.Second
	if !gerrit.IsRecentSubmit(ctx, culprit, maxAge) {
		return handleFailedCommitRevert(ctx, gerritClient, revert,
			"the target of this revert was not committed recently")
	}

	// Check if revert submission is disabled
	if !cfg.GerritConfig.SubmitRevertSettings.Enabled {
		return handleFailedCommitRevert(ctx, gerritClient, revert,
			"LUCI Bisection's revert submission has been disabled")
	}

	// Get the number of reverts committed in the past day
	committedCount, err := datastoreutil.CountLatestRevertsCommitted(ctx, 24)
	if err != nil {
		return err
	}
	// Check the daily limit for revert submissions has not been reached
	if committedCount >= int64(cfg.GerritConfig.SubmitRevertSettings.DailyLimit) {
		return handleFailedCommitRevert(ctx, gerritClient, revert,
			"LUCI Bisection's daily limit for revert submission has been reached")
	}

	// Commit the revert
	// TODO (aredulla): CC sheriffs on rotation
	_, err = gerritClient.CommitRevert(ctx, revert, COMMIT_REVERT_MESSAGE,
		[]*gerritpb.AccountInfo{})
	if err != nil {
		return err
	}

	// Update revert details for commit action
	culpritModel.IsRevertCommitted = true
	culpritModel.RevertCommitTime = clock.Now(ctx)
	err = datastore.Put(ctx, culpritModel)
	if err != nil {
		return errors.Annotate(err,
			"couldn't update suspect revert commit details").Err()
	}

	return nil
}

func handleFailedCommitRevert(ctx context.Context, gerritClient *gerrit.Client,
	revert *gerritpb.ChangeInfo, reason string) error {
	// TODO (aredulla): add sheriffs on rotation as reviewers
	message := fmt.Sprintf(FAILED_COMMIT_REVERT_MESSAGE_TEMPLATE, reason)
	_, err := gerritClient.SendForReview(ctx, revert, message,
		[]*gerritpb.AccountInfo{}, []*gerritpb.AccountInfo{})
	return err
}
