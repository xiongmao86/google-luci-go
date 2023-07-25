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

// Package testfailuredetection analyses recent test failures with
// the changepoint analysis from LUCI analysis, and select test failures to bisect.
package testfailuredetection

import (
	"context"
	"math"
	"time"

	"go.chromium.org/luci/bisection/internal/lucianalysis"
	"go.chromium.org/luci/bisection/model"
	pb "go.chromium.org/luci/bisection/proto/v1"
	tpb "go.chromium.org/luci/bisection/task/proto"
	"go.chromium.org/luci/bisection/util"
	"go.chromium.org/luci/bisection/util/datastoreutil"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server"

	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/tq"
	"google.golang.org/protobuf/proto"
)

const (
	taskClass = "test-failure-detection"
	queue     = "test-failure-detection"
)

// RegisterTaskClass registers the task class for tq dispatcher.
func RegisterTaskClass(srv *server.Server, luciAnalysisProject string) error {
	ctx := srv.Context
	ac, err := lucianalysis.NewClient(ctx, srv.Options.CloudProject, luciAnalysisProject)
	if err != nil {
		return err
	}
	srv.RegisterCleanup(func(context.Context) {
		ac.Close()
	})
	tq.RegisterTaskClass(tq.TaskClass{
		ID:        taskClass,
		Prototype: (*tpb.TestFailureDetectionTask)(nil),
		Queue:     queue,
		Kind:      tq.NonTransactional,
		Handler: func(c context.Context, payload proto.Message) error {
			task := payload.(*tpb.TestFailureDetectionTask)
			logging.Infof(c, "Processing test failure detection task with project = %s", task.Project)
			d := &TestFailureDetector{Lucianalysis: ac}
			return d.Find(ctx, task)
		},
	})
	return nil
}

// Schedule enqueues a task to find test failures to bisect.
func Schedule(ctx context.Context, task *tpb.TestFailureDetectionTask) error {
	return tq.AddTask(ctx, &tq.Task{Payload: task})
}

type analysisClient interface {
	ReadTestFailures(ctx context.Context, opts lucianalysis.ReadTestFailuresOptions) ([]*lucianalysis.BuilderRegressionGroup, error)
}

type TestFailureDetector struct {
	Lucianalysis analysisClient
}

func (d *TestFailureDetector) Find(ctx context.Context, task *tpb.TestFailureDetectionTask) error {
	opts := lucianalysis.ReadTestFailuresOptions{
		Project:          task.Project,
		VariantPredicate: task.VariantPredicate,
	}
	groups, err := d.Lucianalysis.ReadTestFailures(ctx, opts)
	if err != nil {
		return err
	}
	logging.Infof(ctx, "%v", groups)
	if len(groups) == 0 {
		return nil
	}
	sortable := []*sortableTestFailureGroup{}
	for _, g := range groups {
		testFailures, err := toTestFailureModels(task.Project, g)
		if err != nil {
			return err
		}
		primaryTestFailure := testFailures[0]
		rs, err := redundancyScore(ctx, primaryTestFailure)
		if err != nil {
			return err
		}
		primaryTestFailure.RedundancyScore = rs
		sortable = append(sortable, &sortableTestFailureGroup{
			testFailures:          testFailures,
			redundancyScore:       rs,
			regressionEndPosition: g.RegressionEndPosition.Int64,
		})
	}
	testFailureToBisect := First(sortable).testFailures
	if testFailureToBisect[0].RedundancyScore == 1 {
		// All test failures are redundant, don't send any task to bisector.
		return nil
	}
	analysisID, err := saveFailureAnalysis(ctx, testFailureToBisect)
	if err != nil {
		return err
	}
	logging.Infof(ctx, "bisection analysis: %v", analysisID)
	return nil
}

func saveFailureAnalysis(ctx context.Context, testFailures []*model.TestFailure) (int64, error) {
	testFailureAnalysis := &model.TestFailureAnalysis{
		ID:         0,
		CreateTime: time.Now(),
		RunStatus:  pb.AnalysisRunStatus_SCHEDULED,
		Priority:   160,
	}
	err := datastore.RunInTransaction(ctx, func(ctx context.Context) error {
		if err := datastore.Put(ctx, testFailureAnalysis); err != nil {
			return err
		}
		for _, testFailure := range testFailures {
			testFailure.AnalysisKey = datastore.KeyForObj(ctx, testFailureAnalysis)
		}
		if err := datastore.Put(ctx, testFailures); err != nil {
			return err
		}
		return nil
	}, nil)
	if err != nil {
		return 0, err
	}
	return testFailureAnalysis.ID, nil
}

func toTestFailureModels(project string, group *lucianalysis.BuilderRegressionGroup) ([]*model.TestFailure, error) {
	testFailures := make([]*model.TestFailure, len(group.TestVariants))
	for i, tv := range group.TestVariants {
		variant, err := util.VariantPB(tv.Variant.String())
		if err != nil {
			return nil, err
		}
		testFailures[i] = &model.TestFailure{
			ID:          0,
			Project:     project,
			TestID:      tv.TestID.String(),
			VariantHash: tv.VariantHash.String(),
			Variant:     variant,
			RefHash:     group.RefHash.String(),
			Ref: &pb.SourceRef{System: &pb.SourceRef_Gitiles{
				Gitiles: &pb.GitilesRef{
					Host:    group.Ref.Gitiles.Host.String(),
					Project: group.Ref.Gitiles.Project.String(),
					Ref:     group.Ref.Gitiles.Ref.String(),
				},
			}},
			RegressionStartPosition:  group.RegressionStartPosition.Int64,
			RegressionEndPosition:    group.RegressionEndPosition.Int64,
			StartPositionFailureRate: group.StartPositionFailureRate,
			EndPositionFailureRate:   group.EndPositionFailureRate,
			IsPrimary:                i == 0,
			IsDiverged:               false,
			AnalysisKey:              nil,
			RedundancyScore:          0,
			StartHour:                group.StartHour.Timestamp,
		}
	}
	return testFailures, nil
}

func redundancyScore(c context.Context, tf *model.TestFailure) (float64, error) {
	sameTestVariant, err := datastoreutil.GetTestFailures(c, tf.Project, tf.TestID, tf.RefHash, tf.VariantHash)
	if err != nil {
		return 0, err
	}
	for _, a := range sameTestVariant {
		if numberOfOverlapCommit(tf.RegressionStartPosition, tf.RegressionEndPosition,
			a.RegressionStartPosition, a.RegressionEndPosition) > 0 {
			return 1, nil
		}
	}
	maxOverlap := float64(0)
	sameTest, err := datastoreutil.GetTestFailures(c, tf.Project, tf.TestID, tf.RefHash, "")
	for _, t := range sameTest {
		overlap := regressionRangeOverlap(tf.RegressionStartPosition, tf.RegressionEndPosition,
			t.RegressionStartPosition, t.RegressionEndPosition)
		maxOverlap = math.Max(maxOverlap, overlap)
	}
	return maxOverlap, nil
}

func numberOfOverlapCommit(rl1, ru1, rl2, ru2 int64) float64 {
	return math.Min(float64(ru1), float64(ru2)) - math.Max(float64(rl1), float64(rl2)) + 1
}

func regressionRangeOverlap(rl1, ru1, rl2, ru2 int64) float64 {
	return math.Max(0, numberOfOverlapCommit(rl1, ru1, rl2, ru2)) / float64(ru1-rl1+ru2-rl2+2)
}
