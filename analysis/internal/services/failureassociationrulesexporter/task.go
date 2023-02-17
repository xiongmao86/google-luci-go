// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package failureassociationrulesexporter

import (
	"context"
	"time"

	"cloud.google.com/go/bigquery"

	"go.chromium.org/luci/analysis/internal/clustering/rules"
	"go.chromium.org/luci/analysis/internal/rulebq"
	bqpb "go.chromium.org/luci/analysis/proto/bq"
	analysispb "go.chromium.org/luci/analysis/proto/v1"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/span"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type RuleBqClient interface {
	// Insert inserts the given rows into BigQuery.
	Insert(ctx context.Context, rows []*bqpb.FailureAssociationRulesHistoryRow) error
	// GetNewestLastUpdated get the largest value in the lastUpdated field from the BigQuery table.
	GetNewestLastUpdated(ctx context.Context) (*bigquery.NullTimestamp, error)
}

// CronHandler is the entry-point to the export failure association rules. It is triggered by a cron job configured in
// cron.yaml.
func CronHandler(ctx context.Context, projectID string) error {
	client, err := rulebq.NewClient(ctx, projectID)
	if err != nil {
		logging.Errorf(ctx, "failed to create client for project %s: %s", projectID, err)
		return err
	}
	defer client.Close()
	return exportRules(ctx, client, time.Now())
}

func exportRules(ctx context.Context, client RuleBqClient, exportTime time.Time) error {
	lastUpdate, err := client.GetNewestLastUpdated(ctx)
	if err != nil {
		logging.Errorf(ctx, "failed to get newest lastUpdate: %s", err)
		return err
	}
	deltaSince := rules.StartingEpoch
	if lastUpdate.Valid {
		deltaSince = lastUpdate.Timestamp
	}
	txn, cancel := span.ReadOnlyTransaction(ctx)
	defer cancel()
	updatedRules, err := rules.ReadDeltaAllProjects(txn, deltaSince)
	if err != nil {
		logging.Errorf(ctx, "failed to read updated rules for time since %s: %s", deltaSince, err)
		return err
	}
	bqRules := []*bqpb.FailureAssociationRulesHistoryRow{}
	for _, r := range updatedRules {
		bqRules = append(bqRules, toFailureAssociationRulesHistoryRow(r, exportTime))
	}
	if err := client.Insert(ctx, bqRules); err != nil {
		logging.Errorf(ctx, "failed to insert updated rules: %s", err)
		return err
	}
	return nil
}

func toFailureAssociationRulesHistoryRow(rule *rules.FailureAssociationRule, exportTime time.Time) *bqpb.FailureAssociationRulesHistoryRow {
	return &bqpb.FailureAssociationRulesHistoryRow{
		Project:              rule.Project,
		RuleId:               rule.RuleID,
		RuleDefinition:       rule.RuleDefinition,
		CreationTime:         timestamppb.New(rule.CreationTime),
		LastUpdated:          timestamppb.New(rule.LastUpdated),
		PredicateLastUpdated: timestamppb.New(rule.PredicateLastUpdated),
		Bug: &bqpb.FailureAssociationRulesHistoryRow_Bug{
			System: rule.BugID.System,
			Id:     rule.BugID.ID,
		},
		IsActive:                         rule.IsActive,
		IsManagingBug:                    rule.IsManagingBug,
		IsManagingBugPriority:            rule.IsManagingBugPriority,
		IsManagingBugPriorityLastUpdated: timestamppb.New(rule.IsManagingBugPriorityLastUpdated),
		SourceCluster: &analysispb.ClusterId{
			Algorithm: rule.SourceCluster.Algorithm,
			Id:        rule.SourceCluster.ID,
		},
		ExportedTime: timestamppb.New(exportTime),
	}
}
