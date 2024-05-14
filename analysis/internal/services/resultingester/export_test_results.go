// Copyright 2024 The LUCI Authors.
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

package resultingester

import (
	"context"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/auth/realms"

	"go.chromium.org/luci/analysis/internal/testresults/exporter"
	"go.chromium.org/luci/analysis/internal/tracing"
)

func NewTestResultsExporter(client exporter.InsertClient) *TestResultsExporter {
	exporter := exporter.NewExporter(client)
	return &TestResultsExporter{
		exporter: exporter,
	}
}

type TestResultsExporter struct {
	exporter *exporter.Exporter
}

func (TestResultsExporter) Name() string {
	return "export-test-results"
}

func (e *TestResultsExporter) Ingest(ctx context.Context, input Inputs) (err error) {
	ctx, s := tracing.Start(ctx, "go.chromium.org/luci/analysis/internal/services/resultingester.ExportTestResults.Ingest")
	defer func() { tracing.End(s, err) }()

	// Export test verdicts.
	exportOptions := exporter.Options{
		RootInvocationID: input.RootInvocationID,
		RootRealm:        realms.Join(input.Project, input.SubRealm),
		PartitionTime:    input.PartitionTime,
		Parent:           input.Parent,
		Sources:          input.Sources,
	}
	err = e.exporter.Export(ctx, input.Verdicts, exportOptions)
	if err != nil {
		return errors.Annotate(err, "export").Err()
	}
	return nil
}
