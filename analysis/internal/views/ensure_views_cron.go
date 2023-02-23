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

// Package views contains methods to interact with BigQuery views.
package views

import (
	"context"

	"cloud.google.com/go/bigquery"
	"go.chromium.org/luci/analysis/internal/bqutil"
	"go.chromium.org/luci/analysis/internal/config"
	"go.chromium.org/luci/common/bq"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/caching"
	"google.golang.org/api/iterator"
)

var schemaApplyer = bq.NewSchemaApplyer(caching.RegisterLRUCache(50))

var datasetViewQuerys = map[string]map[string]*bigquery.TableMetadata{
	"internal": {
		"failure_association_rules": &bigquery.TableMetadata{
			ViewQuery: `WITH items as (
			SELECT
			   ARRAY_AGG(cfr1 ORDER BY cfr1.last_updated DESC LIMIT 1)[OFFSET(0)] as row
			   FROM internal.failure_association_rules_history cfr1
			   GROUP BY cfr1.project, cfr1.rule_id )
			SELECT
			   row.*
			FROM items
		`},
	},
}

type makeTableMetadata func(luciProject string) *bigquery.TableMetadata

var luciProjectViewQuerys = map[string]makeTableMetadata{
	"failure_association_rules": func(luciProject string) *bigquery.TableMetadata {
		return &bigquery.TableMetadata{
			ViewQuery: `SELECT *
			FROM internal.failure_association_rules
			WHERE project = "` + luciProject + `"
		`}
	},
}

// CronHandler is then entry-point for the ensure views cron job.
func CronHandler(ctx context.Context, gcpProject string) (retErr error) {
	client, err := bqutil.Client(ctx, gcpProject)
	if err != nil {
		return errors.Annotate(err, "failed to create bq client").Err()
	}
	defer func() {
		if err := client.Close(); err != nil && retErr == nil {
			retErr = errors.Annotate(err, "closing bq client").Err()
		}
	}()
	if err := ensureViews(ctx, client); err != nil {
		logging.Errorf(ctx, "failed to ensure views: %s", err)
		return err
	}
	return nil
}

func ensureViews(ctx context.Context, bqClient *bigquery.Client) error {
	// Create views for individual datasets.
	for datasetID, tableSpecs := range datasetViewQuerys {
		for tableName, spec := range tableSpecs {
			table := bqClient.Dataset(datasetID).Table(tableName)
			if err := schemaApplyer.EnsureTable(ctx, table, spec); err != nil {
				return errors.Annotate(err, "failed to ensure view %s", tableName).Err()
			}
		}
	}
	// Get datasets for luci projects.
	datasetIDs, err := projectDatasets(ctx, bqClient)
	if err != nil {
		return errors.Annotate(err, "failed to get luci project datasets").Err()
	}
	// Create views that is common to each luci project's dataset.
	for _, projectDatasetID := range datasetIDs {
		if err := createViewsForLuciDataset(ctx, bqClient, projectDatasetID, luciProjectViewQuerys); err != nil {
			return errors.Annotate(err, "failed to ensure view for luci project dataset %s", projectDatasetID).Err()
		}
	}
	return nil
}

// createViewsForDataset creates views with the given tableSpecs under the given datasetID
func createViewsForLuciDataset(
	ctx context.Context,
	bqClient *bigquery.Client,
	datasetID string,
	tableSpecs map[string]makeTableMetadata,
) error {
	luciProject, err := bqutil.ProjectForDataset(datasetID)
	if err != nil {
		return errors.Annotate(err, "failed to get luci project with dataset name %s", datasetID).Err()
	}
	for tableName, specFunc := range tableSpecs {
		table := bqClient.Dataset(datasetID).Table(tableName)
		spec := specFunc(luciProject)
		if err := schemaApplyer.EnsureTable(ctx, table, spec); err != nil {
			return errors.Annotate(err, "failed to ensure view %s", tableName).Err()
		}
	}
	return nil
}

// projectDatasets returnes existing datasets that is for luci project.
func projectDatasets(ctx context.Context, bqClient *bigquery.Client) ([]string, error) {
	projectCfg, err := config.Projects(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "failed to get project configs").Err()
	}
	datasetIDs, err := listDatasetIDs(ctx, bqClient)
	if err != nil {
		return nil, errors.Annotate(err, "failed to list gcp datasets").Err()
	}
	projectDatasetIDs := []string{}
	for project := range projectCfg {
		datasetID, err := bqutil.DatasetForProject(project)
		if err != nil {
			return nil, errors.Annotate(err, "failed to get dataset name for project %s", project).Err()
		}
		if _, ok := datasetIDs[datasetID]; !ok {
			// No dataset provisioned for this luci project.
			continue
		}
		projectDatasetIDs = append(projectDatasetIDs, datasetID)
	}
	return projectDatasetIDs, nil
}

// listDatasetIDs returns all dataset ids as keys in a map for a gcp project.
func listDatasetIDs(ctx context.Context, bqClient *bigquery.Client) (map[string]bool, error) {
	datasets := map[string]bool{}
	di := bqClient.Datasets(ctx)
	for {
		d, err := di.Next()
		if err == iterator.Done {
			break
		} else if err != nil {
			return nil, err
		}
		datasets[d.DatasetID] = true
	}
	return datasets, nil
}
