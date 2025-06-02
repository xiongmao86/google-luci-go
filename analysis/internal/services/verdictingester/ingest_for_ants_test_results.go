// Copyright 2025 The LUCI Authors.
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

// Package verdictingester defines the top-level task queue which ingests
// test verdicts from ResultDB and pushes it into LUCI Analysis's analysis
// and BigQuery export pipelines.
package verdictingester

import (
	"context"

	"go.chromium.org/luci/common/errors"
	rdbpb "go.chromium.org/luci/resultdb/proto/v1"

	antstestresultexporter "go.chromium.org/luci/analysis/internal/ants/testresults/exporter"
	"go.chromium.org/luci/analysis/internal/tasks/taskspb"
	"go.chromium.org/luci/analysis/internal/tracing"
)

// AnTSTestResultExporter is an ingestion stage that exports Android test results to BigQuery.
// It implements IngestionSink.
type AnTSTestResultExporter struct {
	exporter *antstestresultexporter.Exporter
}

// Name returns a unique name for the ingestion stage.
func (AnTSTestResultExporter) Name() string {
	return "export-ants-test-results"
}

func (e *AnTSTestResultExporter) Ingest(ctx context.Context, input Inputs) (err error) {
	return ingestForAnTSTestResultExport(ctx, e.exporter, input.Verdicts, input.Invocation, input.Payload)
}

func ingestForAnTSTestResultExport(ctx context.Context, antsExporter *antstestresultexporter.Exporter,
	testVariants []*rdbpb.TestVariant, inv *rdbpb.Invocation, payload *taskspb.IngestTestVerdicts) (err error) {

	ctx, s := tracing.Start(ctx, "go.chromium.org/luci/analysis/internal/services/verdictingester.ingestForAnTSTestResultExport")
	defer func() { tracing.End(s, err) }()

	// only export Android project.
	if payload.Project != "android" {
		return nil
	}

	exportOptions := antstestresultexporter.ExportOptions{
		Invocation: inv,
	}
	err = antsExporter.Export(ctx, testVariants, exportOptions)
	if err != nil {
		return errors.Fmt("export test_results: %w", err)
	}
	return nil
}
