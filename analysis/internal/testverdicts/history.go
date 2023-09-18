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

package testverdicts

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cloud.google.com/go/bigquery"
	"go.opentelemetry.io/otel/attribute"
	"google.golang.org/api/iterator"

	"go.chromium.org/luci/analysis/internal/aip"
	"go.chromium.org/luci/analysis/internal/bqutil"
	"go.chromium.org/luci/analysis/internal/testverdicts/metrics"
	"go.chromium.org/luci/analysis/internal/tracing"
	"go.chromium.org/luci/common/errors"
)

const MetricValueColumnSuffix = "value"

type ReadTestVerdictsHistoryOptions struct {
	Project       string
	FailureFilter *aip.Filter
	Days          int32
	Metrics       []metrics.Definition
	Realms        []string
}

type ReadTestVerdictsHistoryDay struct {
	Date         time.Time
	MetricValues map[metrics.ID]int32
	Realms       []string
}

var TestVerdictsTable = aip.NewTable().WithColumns(
	aip.NewColumn().WithFieldPath("test_id").WithDatabaseName("test_id").FilterableImplicitly().Build(),
	aip.NewColumn().WithFieldPath("realm").WithDatabaseName("realm").Filterable().Build(),
	aip.NewColumn().WithFieldPath("variant_hash").WithDatabaseName("variant_hash").Filterable().Build(),
	aip.NewColumn().WithFieldPath("variant").WithDatabaseName("variant").KeyValue().Filterable().Build(),
	aip.NewColumn().WithFieldPath("tags").WithDatabaseName("tags").KeyValue().Filterable().Build(),
).Build()

// ReadTestVerdictsHistory the history of metrics for test verdicts.
// If the dataset for the LUCI project does not exist, returns ProjectNotExistsErr.
func (c *Client) ReadTestVerdictsHistory(ctx context.Context, options ReadTestVerdictsHistoryOptions) (ret []*ReadTestVerdictsHistoryDay, err error) {
	ctx, s := tracing.Start(ctx, "go.chromium.org/luci/analysis/internal/testverdicts.ReadTestVerdictsHistory",
		attribute.String("project", options.Project),
	)
	defer func() { tracing.End(s, err, attribute.Int("outcome", len(ret))) }()

	// Note that the content of the filter and order_by clause is untrusted
	// user input and is validated as part of the Where/OrderBy clause
	// generation here.
	const parameterPrefix = "w_"
	whereClause, parameters, err := TestVerdictsTable.WhereClause(options.FailureFilter, parameterPrefix)
	if err != nil {
		return nil, errors.Annotate(err, "verdict_filter").Tag(InvalidArgumentTag).Err()
	}

	var precomputeList []string
	var metricSelectList []string
	for _, metric := range options.Metrics {
		filterIdentifier := metric.ColumnName("filter")
		filterSQL := "TRUE"
		if metric.FilterSQL != "" {
			filterSQL = metric.FilterSQL
		}
		precomputeList = append(precomputeList, fmt.Sprintf("%s AS %s,", filterSQL, filterIdentifier))

		var itemIdentifier string
		if metric.CountSQL != "" {
			itemIdentifier = metric.ColumnName("item")
			precomputeList = append(precomputeList, fmt.Sprintf("%s AS %s,", metric.CountSQL, itemIdentifier))
		}

		metricColumnName := metric.ColumnName(MetricValueColumnSuffix)

		var metricExpr string
		if metric.CountSQL != "" {
			metricExpr = fmt.Sprintf("COUNT(DISTINCT IF(%s, %s, NULL))", filterIdentifier, itemIdentifier)
		} else {
			metricExpr = fmt.Sprintf("COUNTIF(%s)", filterIdentifier)
		}

		metricSelect := fmt.Sprintf("%s AS %s,", metricExpr, metricColumnName)
		metricSelectList = append(metricSelectList, metricSelect)
	}

	sql := `
		WITH variants AS (
			SELECT
				DATE(partition_time) as partition_day,
				test_id,
				variant_hash,
				` + strings.Join(precomputeList, "\n") + `				
			FROM test_verdicts AS f
			WHERE f.partition_time >= TIMESTAMP_SUB(TIMESTAMP_TRUNC(CURRENT_TIMESTAMP(), DAY), INTERVAL @days DAY)
				AND project = @project
				AND (` + whereClause + `)
				AND realm IN UNNEST(@realms)
			GROUP BY partition_day, test_id, variant_hash
		)
		SELECT
			TIMESTAMP(day) as day,
			` + strings.Join(metricSelectList, "\n") + `
		FROM UNNEST(
			GENERATE_DATE_ARRAY(
				DATE_SUB(CURRENT_DATE(), INTERVAL @days - 1 DAY),
				CURRENT_DATE()
			)
		) day
		LEFT JOIN failures_precompute ON day = partition_day
		GROUP BY day
		ORDER BY day ASC
	`
	q := c.bqClient.Query(sql)
	q.DefaultDatasetID = bqutil.InternalDatasetID
	q.Parameters = toBigQueryParameters(parameters)
	q.Parameters = append(q.Parameters,
		bigquery.QueryParameter{Name: "project", Value: options.Project},
		bigquery.QueryParameter{Name: "realms", Value: options.Realms},
		bigquery.QueryParameter{Name: "days", Value: options.Days})
	job, err := q.Run(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "querying cluster history").Err()
	}
	it, err := job.Read(ctx)
	if err != nil {
		return nil, handleJobReadError(err)
	}
	days := []*ReadTestVerdictsHistoryDay{}
	for {
		rowVals := map[string]bigquery.Value{}
		err := it.Next(&rowVals)
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, errors.Annotate(err, "obtain next cluster history day row").Err()
		}
		row := &ReadTestVerdictsHistoryDay{Date: rowVals["day"].(time.Time)}
		row.MetricValues = map[metrics.ID]int32{}
		for _, metric := range options.Metrics {
			row.MetricValues[metric.ID] = int32(rowVals[metric.ColumnName(MetricValueColumnSuffix)].(int64))
		}
		days = append(days, row)
	}
	return days, nil
}

func toBigQueryParameters(pars []aip.QueryParameter) []bigquery.QueryParameter {
	result := make([]bigquery.QueryParameter, 0, len(pars))
	for _, p := range pars {
		result = append(result, bigquery.QueryParameter{
			Name:  p.Name,
			Value: p.Value,
		})
	}
	return result
}
