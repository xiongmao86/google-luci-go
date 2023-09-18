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

package rpc

import (
	"context"

	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/analysis/internal/aip"
	"go.chromium.org/luci/analysis/internal/config/compiledcfg"
	"go.chromium.org/luci/analysis/internal/perms"
	"go.chromium.org/luci/analysis/internal/testverdicts"
	"go.chromium.org/luci/analysis/internal/testverdicts/metrics"
	"go.chromium.org/luci/analysis/pbutil"
	pb "go.chromium.org/luci/analysis/proto/v1"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/grpc/appstatus"
)

type TestVerdictsClient interface {
	ReadTestVerdictsHistory(ctx context.Context, options testverdicts.ReadTestVerdictsHistoryOptions) (ret []*testverdicts.ReadTestVerdictsHistoryDay, err error)
}

type testVerdictsServer struct {
	testVerdictsClient TestVerdictsClient
}

func NewTestVerdictsServer(testVerdictsClient TestVerdictsClient) *pb.DecoratedTestVerdicts {
	return &pb.DecoratedTestVerdicts{
		Prelude:  checkAllowedPrelude,
		Service:  &testVerdictsServer{testVerdictsClient: testVerdictsClient},
		Postlude: gRPCifyAndLogPostlude,
	}
}

// QueryHistory clusters a list of test failures. See proto definition for more.
func (c *testVerdictsServer) QueryHistory(ctx context.Context, req *pb.QueryTestVerdictsHistoryRequest) (*pb.QueryTestVerdictsHistoryResponse, error) {
	if err := pbutil.ValidateProject(req.Project); err != nil {
		return nil, invalidArgumentError(errors.Annotate(err, "project").Err())
	}

	if err := perms.VerifyProjectPermissions(ctx, req.Project, perms.PermExpensiveClusterQueries, perms.PermGetConfig); err != nil {
		return nil, err
	}

	cfg, err := readProjectConfig(ctx, req.Project)
	if err != nil {
		return nil, err
	}

	opts := testverdicts.ReadTestVerdictsHistoryOptions{
		Project: req.Project,
		Days:    req.Days,
	}

	opts.FailureFilter, err = aip.ParseFilter(req.FailureFilter)
	if err != nil {
		return nil, invalidArgumentError(errors.Annotate(err, "failure_filter").Err())
	}

	opts.Metrics, err = testVerdictsMetricsByName(req.Project, cfg, req.Metrics)
	if err != nil {
		return nil, invalidArgumentError(err)
	}

	realms, err := perms.QueryRealmsNonEmpty(ctx, req.Project, nil, perms.ListTestResultsAndExonerations...)
	if err != nil {
		// If the user has permission in no realms, QueryRealmsNonEmpty
		// will return an appstatus error PERMISSION_DENIED.
		// Otherwise, e.g. in case AuthDB was unavailable, the error will
		// not be an appstatus error and the client will get an internal
		// server error.
		return nil, err
	}
	opts.Realms = realms

	days, err := c.testVerdictsClient.ReadTestVerdictsHistory(ctx, opts)
	if err != nil {
		if err == testverdicts.ProjectNotExistsErr {
			return nil, appstatus.Error(codes.NotFound,
				"LUCI Analysis BigQuery dataset not provisioned for project or test verdicts not yet available")
		}
		return nil, errors.Annotate(err, "cluster history").Err()
	}

	response := &pb.QueryTestVerdictsHistoryResponse{}
	if len(days) == 0 {
		return response, nil
	}

	for _, day := range days {
		metrics := make(map[string]int32)
		for id, value := range day.MetricValues {
			metrics[id.String()] = value
		}
		response.Days = append(response.Days, &pb.TestVerdictsHistoryDay{
			Metrics: metrics,
			Date:    day.Date.Format("2006-01-02"),
		})
	}
	return response, nil
}

// metricsByName retrieves the metrics with the given names from a
// given LUCI Project and configuration. If the metrics are not
// from the given LUCI Project, an error will be returned.
func testVerdictsMetricsByName(project string, cfg *compiledcfg.ProjectConfig, names []string) ([]metrics.Definition, error) {
	results := make([]metrics.Definition, 0, len(names))
	for _, name := range names {
		metricProject, id, err := parseTestVerdictsProjectMetricName(name)
		if err != nil {
			return nil, err
		}
		if metricProject != project {
			return nil, errors.Reason("metric %s cannot be used as it is from a different LUCI Project", name).Err()
		}
		metric, err := metrics.ByID(id)
		if err != nil {
			return nil, err
		}
		projectMetric := metric.AdaptToProject(project, cfg.Config.Metrics)
		results = append(results, projectMetric)
	}
	return results, nil
}
