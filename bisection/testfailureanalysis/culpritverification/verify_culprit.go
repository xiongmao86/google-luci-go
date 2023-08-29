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

	"go.chromium.org/luci/bisection/internal/lucianalysis"
	tpb "go.chromium.org/luci/bisection/task/proto"
	"go.chromium.org/luci/bisection/util/loggingutil"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/tq"
	"google.golang.org/protobuf/proto"
)

const (
	taskClass = "test-failure-culprit-verification"
	queue     = "test-failure-culprit-verification"
)

var taskClassRef = tq.RegisterTaskClass(tq.TaskClass{
	ID:        taskClass,
	Prototype: (*tpb.TestFailureCulpritVerificationTask)(nil),
	Queue:     queue,
	Kind:      tq.NonTransactional,
})

// RegisterTaskClass registers the task class for tq dispatcher.
func RegisterTaskClass(srv *server.Server, luciAnalysisProject string) error {
	ctx := srv.Context
	client, err := lucianalysis.NewClient(ctx, srv.Options.CloudProject, luciAnalysisProject)
	if err != nil {
		return err
	}
	srv.RegisterCleanup(func(context.Context) {
		client.Close()
	})
	handler := func(ctx context.Context, payload proto.Message) error {
		task := payload.(*tpb.TestFailureCulpritVerificationTask)
		analysisID := task.GetAnalysisId()
		loggingutil.SetAnalysisID(ctx, analysisID)
		logging.Infof(ctx, "Processing culprit verification for test failure bisection task with id = %d", analysisID)
		return nil
	}
	taskClassRef.AttachHandler(handler)
	return nil
}

func Schedule(ctx context.Context, analysisID int64, suspectKeyStr string) error {
	return tq.AddTask(ctx, &tq.Task{
		Payload: &tpb.TestFailureCulpritVerificationTask{
			AnalysisId: analysisID,
			SuspectKey: suspectKeyStr,
		},
		Title: fmt.Sprintf("test_failure_culprit_verification_%d_%s", analysisID, suspectKeyStr),
	})
}
