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

package rpcs

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"

	apipb "go.chromium.org/luci/swarming/proto/api_v2"
	"go.chromium.org/luci/swarming/server/acls"
	"go.chromium.org/luci/swarming/server/model"
)

// GetResult implents the GetResult RPC.
func (*TasksServer) GetResult(ctx context.Context, req *apipb.TaskIdWithPerfRequest) (*apipb.TaskResultResponse, error) {
	if req.TaskId == "" {
		return nil, status.Errorf(codes.InvalidArgument, "task_id is required")
	}
	trKey, err := model.TaskIDToRequestKey(ctx, req.TaskId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "task_id %s: %s", req.TaskId, err)
	}
	trs := &model.TaskResultSummary{Key: model.TaskResultSummaryKey(ctx, trKey)}
	err = datastore.Get(ctx, trs)
	switch {
	case errors.Is(err, datastore.ErrNoSuchEntity):
		return nil, status.Errorf(codes.NotFound, "no such task")
	case err != nil:
		logging.Errorf(ctx, "Error fetching TaskResultSummary %s: %s", req.TaskId, err)
		return nil, status.Errorf(codes.Internal, "datastore error fetching the task")
	}
	res := State(ctx).ACL.CheckTaskPerm(ctx, trs.TaskAuthInfo(), acls.PermTasksGet)
	if !res.Permitted {
		return nil, res.ToGrpcErr()
	}
	resp := &apipb.TaskResultResponse{
		TaskId:              req.TaskId,
		BotDimensions:       trs.BotDimensions.ToProto(),
		BotId:               trs.BotID.Get(),
		BotVersion:          trs.BotVersion,
		BotLogsCloudProject: trs.BotLogsCloudProject,
		CompletedTs:         trs.CompletedTsToProto(),
		CostSavedUsd:        float32(trs.CostSavedUSD),
		CreatedTs:           trs.CreatedTsToProto(),
		DedupedFrom:         trs.DedupedFrom,
		Duration:            float32(trs.DurationSecs.Get()),
		ExitCode:            trs.ExitCode.Get(),
		Failure:             trs.Failure,
		ModifiedTs:          trs.ModifiedTsToProto(),
		CasOutputRoot:       trs.CASOutputRoot.ToProto(),
		ServerVersions:      trs.ServerVersions,
		StartedTs:           trs.StartedTsToProto(),
		State:               trs.State,
		AbandonedTs:         trs.AbandonedTsToProto(),
		Name:                trs.RequestName,
		Tags:                trs.Tags,
		User:                trs.RequestUser,
		CipdPins:            trs.CIPDPinsToProto(),
		CurrentTaskSlice:    int32(trs.CurrentTaskSlice),
		ResultdbInfo:        trs.ResultDBInfo.ToProto(),
		MissingCas:          trs.MissingCASToProto(),
		MissingCipd:         trs.MissingCIPDToProto(),
		CostsUsd:            trs.CostsUSD(),
		RunId:               trs.TaskRunID(),
	}
	if req.IncludePerformanceStats {
		ps := trs.PerformanceStats(ctx)
		if ps != nil {
			resp.PerformanceStats = ps.ToProto(ctx)
		}
	}
	return resp, nil
}
