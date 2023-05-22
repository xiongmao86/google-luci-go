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

package rpc

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/realms"

	"go.chromium.org/luci/analysis/internal/analysis/metrics"
	"go.chromium.org/luci/analysis/internal/perms"
	configpb "go.chromium.org/luci/analysis/proto/config"
	pb "go.chromium.org/luci/analysis/proto/v1"
)

type projectServer struct{}

func NewProjectsServer() *pb.DecoratedProjects {
	return &pb.DecoratedProjects{
		Prelude:  checkAllowedPrelude,
		Service:  &projectServer{},
		Postlude: gRPCifyAndLogPostlude,
	}
}

func (*projectServer) GetConfig(ctx context.Context, req *pb.GetProjectConfigRequest) (*pb.ProjectConfig, error) {
	project, err := parseProjectConfigName(req.Name)
	if err != nil {
		return nil, invalidArgumentError(errors.Annotate(err, "name").Err())
	}

	if err := perms.VerifyProjectPermissions(ctx, project, perms.PermGetConfig); err != nil {
		return nil, err
	}

	// Fetch a recent project configuration.
	// (May be a recent value that was cached.)
	cfg, err := readProjectConfig(ctx, project)
	if err != nil {
		return nil, err
	}

	logging.Errorf(ctx, "Project config is: %v", cfg.Config)

	response := &pb.ProjectConfig{
		Name:      fmt.Sprintf("projects/%s/config", project),
		BugSystem: pb.ProjectConfig_BugSystem(cfg.Config.BugSystem),
	}
	if cfg.Config.Monorail != nil {
		response.Monorail = &pb.ProjectConfig_Monorail{
			Project:       cfg.Config.Monorail.Project,
			DisplayPrefix: cfg.Config.Monorail.DisplayPrefix,
		}

		thresholds := []*pb.MonorailPriorityThreshold{}
		for _, monorailPriorityThreshold := range cfg.Config.Monorail.GetPriorities() {
			priorityThreshold := &pb.MonorailPriorityThreshold{
				Priority:  monorailPriorityThreshold.GetPriority(),
				Threshold: convertImpactThreshold(monorailPriorityThreshold.GetThreshold()),
			}
			thresholds = append(thresholds, priorityThreshold)
		}
		response.Monorail.Priorities = thresholds
	}

	if cfg.Config.Buganizer != nil {
		thresholds := []*pb.BuganizerPriorityThreshold{}
		buganizerPriorities := cfg.Config.Buganizer.GetPriorityMappings()
		for _, buganizerPriorityThreshold := range buganizerPriorities {
			priorityThreshold := &pb.BuganizerPriorityThreshold{
				Priority:  pb.BuganizerPriority(buganizerPriorityThreshold.GetPriority()),
				Threshold: convertImpactThreshold(buganizerPriorityThreshold.GetThreshold()),
			}
			thresholds = append(thresholds, priorityThreshold)
		}
		response.Buganizer = &pb.ProjectConfig_Buganizer{
			Priorities: thresholds,
		}
	}

	return response, nil
}

func convertImpactThreshold(threshold *configpb.ImpactThreshold) *pb.ImpactThreshold {
	result := &pb.ImpactThreshold{}
	if threshold == nil {
		return result
	}

	convertMetricThreshold := func(m *configpb.MetricThreshold) *pb.ImpactThreshold_MetricThreshold {
		return &pb.ImpactThreshold_MetricThreshold{
			OneDay:   m.OneDay,
			ThreeDay: m.ThreeDay,
			SevenDay: m.SevenDay,
		}
	}

	metricThresholds := map[string]*pb.ImpactThreshold_MetricThreshold{}

	if threshold.TestResultsFailed != nil {
		metricThresholds[metrics.Failures.ID.String()] = convertMetricThreshold(threshold.TestResultsFailed)
	}
	if threshold.TestRunsFailed != nil {
		metricThresholds[metrics.TestRunsFailed.ID.String()] = convertMetricThreshold(threshold.TestRunsFailed)
	}
	if threshold.PresubmitRunsFailed != nil {
		metricThresholds[metrics.HumanClsFailedPresubmit.ID.String()] = convertMetricThreshold(threshold.PresubmitRunsFailed)
	}
	if threshold.CriticalFailuresExonerated != nil {
		metricThresholds[metrics.CriticalFailuresExonerated.ID.String()] = convertMetricThreshold(threshold.CriticalFailuresExonerated)
	}
	result.MetricThresholds = metricThresholds
	return result
}

func (*projectServer) List(ctx context.Context, request *pb.ListProjectsRequest) (*pb.ListProjectsResponse, error) {
	readableRealms, err := auth.QueryRealms(ctx, perms.PermGetConfig, "", nil)
	if err != nil {
		return nil, err
	}
	readableProjects := make([]string, 0)
	for _, r := range readableRealms {
		project, realm := realms.Split(r)
		if realm == "@root" {
			readableProjects = append(readableProjects, project)
		}
	}
	// Return projects in a stable order.
	sort.Strings(readableProjects)

	return &pb.ListProjectsResponse{
		Projects: createProjectPbs(readableProjects),
	}, nil
}

func createProjectPbs(projects []string) []*pb.Project {
	projectsPbs := make([]*pb.Project, 0, len(projects))
	for _, project := range projects {
		projectsPbs = append(projectsPbs, &pb.Project{
			Name:        fmt.Sprintf("projects/%s", project),
			DisplayName: strings.Title(project),
			Project:     project,
		})
	}
	return projectsPbs
}
