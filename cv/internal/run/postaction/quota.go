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

package postaction

import (
	"context"
	"fmt"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/cv/internal/run"
)

// CreditQuotaPostActionName is the name of the internal post action that
// credits the quota after the provided is ended.
const CreditQuotaPostActionName = "credit-quota"

func (exe *Executor) creditQuota(ctx context.Context) (string, error) {
	// TODO(yiwzhang): move the credit quota operation here.

	switch nextRun, err := pickNextRunToStart(ctx, exe.Run); {
	case err != nil:
		return "", err
	case nextRun != nil:
		if err := exe.RM.Start(ctx, nextRun.ID); err != nil {
			return "", errors.Annotate(err, "failed to notify run %q to start", nextRun.ID).Tag(transient.Tag).Err()
		}
		return fmt.Sprintf("notified next Run %q to start", nextRun.ID), nil
	}
	return "", nil
}

// pickNextRunToStart search against all eligible pending runs and try to
// find the earliest one.
func pickNextRunToStart(ctx context.Context, curRun *run.Run) (*run.Run, error) {
	var tok *run.PageToken
	var candidate *run.Run
	for {
		// process 25 runs at a time.
		qb := run.ProjectQueryBuilder{
			Project: curRun.ID.LUCIProject(),
			Status:  run.Status_PENDING,
			Limit:   25,
		}.PageToken(tok)

		runs, token, err := qb.LoadRuns(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range runs {
			if r.ConfigGroupID.Name() != curRun.ConfigGroupID.Name() {
				// do not belong to the same config group (i.e. in a different quota
				// namespace).
				continue
			}
			if r.Owner != curRun.Owner {
				// do not belong to the same owner, in other word, not constrained by
				// the same quota.
				continue
			}
			if candidate != nil && candidate.CreateTime.Before(r.CreateTime) {
				// already found a pending run that is created before this run.
				continue
			}
			switch hasPendingDep, err := hasPendingDep(ctx, r); {
			case err != nil:
				return nil, err
			case hasPendingDep:
				continue
			}
			candidate = r
		}
		if token == nil {
			break
		}
		tok = token
	}
	return candidate, nil
}

// hasPendingDep checks whether the provided run has any dep Run that is in
// PENDING status.
func hasPendingDep(ctx context.Context, r *run.Run) (bool, error) {
	if len(r.DepRuns) == 0 { // no deps at all
		return false, nil
	}
	depRuns := make([]*run.Run, len(r.DepRuns))
	for i, depRunID := range r.DepRuns {
		depRuns[i] = &run.Run{ID: depRunID}
	}
	if err := datastore.Get(ctx, depRuns); err != nil {
		return false, errors.Annotate(err, "failed to load depRuns %s", r.DepRuns).Tag(transient.Tag).Err()
	}
	for _, depRun := range depRuns {
		switch depRun.Status {
		case run.Status_STATUS_UNSPECIFIED:
			panic(fmt.Errorf("the status of run %q is not specified", depRun.ID))
		case run.Status_PENDING:
			return true, nil
		}
	}
	return false, nil
}
