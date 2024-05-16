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

// Package joinnew contains methods for joining buildbucket build completions
// with LUCI CV completions and ResultDB invocation finalizations.
package joinnew

import (
	"context"
	"fmt"
	"regexp"

	"cloud.google.com/go/spanner"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/common/tsmon/field"
	"go.chromium.org/luci/common/tsmon/metric"
	"go.chromium.org/luci/server/span"

	ctlpb "go.chromium.org/luci/analysis/internal/ingestion/control/proto"
	"go.chromium.org/luci/analysis/internal/ingestion/controlnew"
)

const (
	// TODO: Removing the hosts after ResultDB PubSub, CVPubSub and GetRun RPC added them.
	// Host name of ResultDB.
	rdbHost = "results.api.cr.dev"
)

var (
	// buildInvocationRE extracts the buildbucket build number from invocations
	// named after a buildbucket build ID.
	buildInvocationRE = regexp.MustCompile(`^build-([0-9]+)$`)
)

var (
	cvBuildInputCounter = metric.NewCounter(
		"analysis/ingestion/join/cv_builds_input",
		"The number of builds for which CV Run completion was received."+
			" Broken down by project of the CV run.",
		nil,
		// The LUCI Project of the CV run.
		field.String("project"))

	cvBuildOutputCounter = metric.NewCounter(
		"analysis/ingestion/join/cv_builds_output",
		"The number of builds associated with a presubmit run which were successfully joined and for which ingestion was queued."+
			" Broken down by project of the CV run.",
		nil,
		// The LUCI Project of the CV run.
		field.String("project"))

	bbBuildInputCounter = metric.NewCounter(
		"analysis/ingestion/join/bb_builds_input",
		"The number of builds for which buildbucket build completion was received."+
			" Broken down by project of the buildbucket build, whether the build"+
			" is part of a presubmit run, and whether the build has a ResultDB invocation.",
		nil,
		// The LUCI Project of the buildbucket run.
		field.String("project"),
		field.Bool("is_presubmit"),
		field.Bool("has_invocation"))

	bbBuildOutputCounter = metric.NewCounter(
		"analysis/ingestion/join/bb_builds_output",
		"The number of builds which were successfully joined and for which ingestion was queued."+
			" Broken down by project of the buildbucket build, whether the build"+
			" is part of a presubmit run, and whether the build has a ResultDB invocation.",
		nil,
		// The LUCI Project of the buildbucket run.
		field.String("project"),
		field.Bool("is_presubmit"),
		field.Bool("has_invocation"))

	rdbInvocationInputCounter = metric.NewCounter(
		"analysis/ingestion/join/rdb_input",
		"The number of ResultDB invocation finalization was received."+
			" Broken down by project of the ResultDB invocation, whether the invocation has a buildbucket build.",
		nil,
		// The LUCI Project of the ResultDB invocation.
		field.String("project"),
		field.Bool("has_buildbucket_build"),
	)

	rdbInvocationOutputCounter = metric.NewCounter(
		"analysis/ingestion/join/rdb_builds_output",
		"The number of invocation which were successfully joined and for which ingestion was queued."+
			" Broken down by project of the ResultDB invocation, whether the invocation has a buildbucket build.",
		nil,
		// The LUCI Project of the ResultDB invocation.
		field.String("project"),
		field.Bool("has_buildbucket_build"),
	)
)

// JoinBuildResult sets the build result for the given build.
//
// An ingestion task is created if all required data for the
// ingestion is available.
//   - for builds part of a presubmit run, we will need to wait
//     for the presubmit run.
//   - for builds with a ResultDB invocation (note this is not
//     mutually exclusive to the above), we will need to wait
//     for the ResultDB invocation.
//
// If none of the above applies, we will start an ingestion
// straight away.
//
// If the build result has already been provided for a build,
// this method has no effect.
func JoinBuildResult(ctx context.Context, buildID int64, buildProject string, isPresubmit, hasInvocation bool, br *ctlpb.BuildResult) error {
	if br == nil {
		return errors.New("build result must be specified")
	}
	resultdbHost := br.ResultdbHost
	if resultdbHost == "" {
		resultdbHost = rdbHost
	}
	ingestionID := controlnew.NewIngestionID(resultdbHost, "", buildID)
	var saved bool
	var createdTask *taskDetails
	f := func(ctx context.Context) error {
		// Reset variables to clear out anything from a previous
		// (failed) try of this transaction to ensure nothing
		// leaks forward.
		saved = false
		createdTask = nil
		entries, err := controlnew.Read(ctx, []controlnew.IngestionID{ingestionID})
		if err != nil {
			return err
		}
		entry := entries[0]
		if entry == nil {
			// Record does not exist. Create it.
			entry = &controlnew.Entry{
				IngestionID: ingestionID,
			}
		}
		// IsPresubmit should be populated and valid if either the build result
		// or presubmit result has been populated.
		if (entry.BuildResult != nil || entry.PresubmitResult != nil) && entry.IsPresubmit != isPresubmit {
			return fmt.Errorf("disagreement about whether build %d is part of presubmit run (got %v, want %v)", buildID, isPresubmit, entry.IsPresubmit)
		}
		// HasInvocation should be populated if either the build or invocation
		// result has already been populated.
		if (entry.BuildResult != nil || entry.InvocationResult != nil) && entry.HasInvocation != hasInvocation {
			return fmt.Errorf("disagreement about whether build %d has an invocation (got %v, want %v)", buildID, hasInvocation, entry.HasInvocation)
		}
		// HasBuildBucketBuild should be populated if InvocationResult has been populated.
		if entry.InvocationResult != nil && !entry.HasBuildBucketBuild {
			return fmt.Errorf("disagreement about whether build %d has an buildbucket build (got %v, want %v)", buildID, true, entry.HasBuildBucketBuild)
		}
		if entry.BuildResult != nil {
			// Build result already recorded. Do not modify and do not
			// create a duplicate ingestion.
			return nil
		}
		entry.HasBuildBucketBuild = true
		entry.IsPresubmit = isPresubmit
		entry.HasInvocation = hasInvocation
		entry.BuildProject = buildProject
		entry.BuildResult = br
		entry.BuildJoinedTime = spanner.CommitTimestamp

		saved = true
		isTaskCreated := createTasksIfNeeded(ctx, entry)
		if isTaskCreated {
			createdTask = newTaskDetails(entry)
			entry.TaskCount = 1
		}

		if err := controlnew.InsertOrUpdate(ctx, entry); err != nil {
			return err
		}
		return nil
	}
	if _, err := span.ReadWriteTransaction(ctx, f); err != nil {
		if _, ok := status.FromError(errors.Unwrap(err)); ok {
			// Spanner gRPC error.
			return transient.Tag.Apply(err)
		}
		return err
	}
	if !saved {
		logging.Warningf(ctx, "build result for build %d was dropped as one was already recorded", buildID)
	}

	// TODO: Export metrics.
	// if saved {
	// 	bbBuildInputCounter.Add(ctx, 1, buildProject, isPresubmit, hasInvocation)
	// }
	if createdTask != nil {
		createdTask.reportMetrics(ctx)
	}
	return nil
}

// JoinPresubmitResult sets the presubmit result for the given builds.
//
// Ingestion task(s) are created for invocations once all required data
// is available.
//
// If the presubmit result has already been provided for a build,
// this method has no effect.
func JoinPresubmitResult(ctx context.Context, presubmitResultByBuildID map[int64]*ctlpb.PresubmitResult, presubmitProject string) error {
	for id, result := range presubmitResultByBuildID {
		if result == nil {
			return errors.Reason("presubmit result for build %q must be specified", id).Err()
		}
	}

	var buildIDsSkipped []int64
	var tasksCreated []*taskDetails
	f := func(ctx context.Context) error {
		// Reset variables to clear out anything from a previous
		// (failed) try of this transaction to ensure nothing
		// leaks forward.
		buildIDsSkipped = nil
		tasksCreated = nil

		var ingestionIDs []controlnew.IngestionID
		var buildIDs []int64
		for id := range presubmitResultByBuildID {
			ingestionID := controlnew.NewIngestionID(rdbHost, "", id)
			ingestionIDs = append(ingestionIDs, ingestionID)
			buildIDs = append(buildIDs, id)
		}

		entries, err := controlnew.Read(ctx, ingestionIDs)
		if err != nil {
			return err
		}
		for i, entry := range entries {
			ingestionID := ingestionIDs[i]
			buildID := buildIDs[i]
			if entry == nil {
				// Record does not exist. Create it.
				entry = &controlnew.Entry{
					IngestionID: ingestionID,
				}
			}
			// IsPresubmit should be populated and valid if either the build result
			// or presubmit result has been populated.
			if (entry.BuildResult != nil || entry.PresubmitResult != nil) && !entry.IsPresubmit {
				return errors.Reason("attempt to save presubmit result on build %d not marked as presubmit", buildID).Err()
			}
			if entry.PresubmitResult != nil {
				// Presubmit result already recorded. Do not modify and do not
				// create a duplicate ingestion.
				buildIDsSkipped = append(buildIDsSkipped, buildID)
				continue
			}
			entry.IsPresubmit = true
			entry.PresubmitProject = presubmitProject
			entry.PresubmitResult = presubmitResultByBuildID[buildID]
			entry.PresubmitJoinedTime = spanner.CommitTimestamp

			isTaskCreated := createTasksIfNeeded(ctx, entry)
			if isTaskCreated {
				tasksCreated = append(tasksCreated, newTaskDetails(entry))
				entry.TaskCount = 1
			}
			if err := controlnew.InsertOrUpdate(ctx, entry); err != nil {
				return err
			}
		}
		return nil
	}
	if _, err := span.ReadWriteTransaction(ctx, f); err != nil {
		if _, ok := status.FromError(errors.Unwrap(err)); ok {
			// Spanner gRPC error.
			return transient.Tag.Apply(err)
		}
		return err
	}
	if len(buildIDsSkipped) > 0 {
		logging.Warningf(ctx, "presubmit result for builds %v were dropped as one was already recorded", buildIDsSkipped)
	}

	// TODO: Export metrics.
	// cvBuildInputCounter.Add(ctx, int64(len(presubmitResultByBuildID)-len(buildIDsSkipped)), presubmitProject)
	for _, task := range tasksCreated {
		task.reportMetrics(ctx)
	}
	return nil
}

// JoinInvocationResult sets the invocation result for the given builds.
//
// Ingestion task(s) are created for builds once all required data
// is available.
//
// If the invocation result has already been provided for a build,
// this method has no effect.
func JoinInvocationResult(ctx context.Context, invocationID, invocationProject string, ir *ctlpb.InvocationResult, buildBucketInvocation bool) error {
	if ir == nil {
		return errors.New("invocation result must be specified")
	}
	var saved bool
	var createdTask *taskDetails
	f := func(ctx context.Context) error {
		// Reset variables to clear out anything from a previous
		// (failed) try of this transaction to ensure nothing
		// leaks forward.
		saved = false
		createdTask = nil

		ingestionID := controlnew.NewIngestionID(rdbHost, invocationID, 0)
		entries, err := controlnew.Read(ctx, []controlnew.IngestionID{ingestionID})
		if err != nil {
			return err
		}
		entry := entries[0]
		if entry == nil {
			// Record does not exist. Create it.
			entry = &controlnew.Entry{
				IngestionID: ingestionID,
			}
		}
		// HasInvocation should be populated if either the build or invocation
		// result has already been populated.
		if (entry.BuildResult != nil || entry.InvocationResult != nil) && !entry.HasInvocation {
			return fmt.Errorf("attempt to save invocation result on invocation %q marked as not having invocation", invocationID)
		}
		if entry.InvocationResult != nil {
			// Invocation result already recorded. Do not modify and
			// do not create a duplicate ingestion.
			return nil
		}
		entry.HasBuildBucketBuild = buildBucketInvocation
		entry.HasInvocation = true
		entry.InvocationProject = invocationProject
		entry.InvocationResult = ir
		entry.InvocationJoinedTime = spanner.CommitTimestamp

		saved = true
		isTaskCreated := createTasksIfNeeded(ctx, entry)
		if isTaskCreated {
			createdTask = newTaskDetails(entry)
			entry.TaskCount = 1
		}

		if err := controlnew.InsertOrUpdate(ctx, entry); err != nil {
			return err
		}
		return nil
	}
	if _, err := span.ReadWriteTransaction(ctx, f); err != nil {
		if _, ok := status.FromError(errors.Unwrap(err)); ok {
			// Spanner gRPC error.
			return transient.Tag.Apply(err)
		}
		return err
	}
	if !saved {
		logging.Warningf(ctx, "invocation result for invocatoin %q was dropped as one was already recorded", invocationID)
	}

	// TODO: Export metrics.
	// if saved {
	// 	rdbInvocationInputCounter.Add(ctx, 1, invocationProject, buildBucketInvocation)
	// }
	if createdTask != nil {
		createdTask.reportMetrics(ctx)
	}
	return nil
}

// taskDetails contains information about a result-ingestion task
// that was created (if any).
type taskDetails struct {
	// HasInvocation is whether this invocation has a Buildbucket build.
	HasBuildBucketBuild bool
	// BuildProject is the LUCI Project that contained the build.
	BuildProject string
	// IsPresubmit is whether this invocation was part of a LUCI CV Run.
	IsPresubmit bool
	// PresubmitProject is the LUCI Project that contained the CV Run.
	// Only set if IsPresubmit is set.
	PresubmitProject string
	// HasInvocation is whether this invocation is  has a ResultDB invocation.
	HasInvocation bool
	// BuildProject is the LUCI Project that contained the invocation
	// (should be the same as the build).
	InvocationProject string
}

func newTaskDetails(e *controlnew.Entry) *taskDetails {
	return &taskDetails{
		HasBuildBucketBuild: e.HasBuildBucketBuild,
		BuildProject:        e.BuildProject,
		IsPresubmit:         e.IsPresubmit,
		PresubmitProject:    e.PresubmitProject,
		HasInvocation:       e.HasInvocation,
		InvocationProject:   e.InvocationProject,
	}
}

func (t *taskDetails) reportMetrics(ctx context.Context) {
	// TODO(beining@): report metrics when the old joining pipeline is deprecated.
}

// createTaskIfNeeded transactionally creates a result-ingestion task
// if all necessary data for the ingestion is available. Returns true if the
// task was created.
func createTasksIfNeeded(ctx context.Context, e *controlnew.Entry) bool {
	joinComplete := (!e.HasBuildBucketBuild || e.BuildResult != nil) &&
		(!e.IsPresubmit || e.PresubmitResult != nil) &&
		(!e.HasInvocation || e.InvocationResult != nil)
	if !joinComplete {
		return false
	}

	// TODO(beining@): schedule verdict ingestion task.
	return true
}
