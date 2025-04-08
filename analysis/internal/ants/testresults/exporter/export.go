// Copyright 2025 The LUCI Authors.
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

package exporter

import (
	"context"
	"fmt"
	"time"

	"go.chromium.org/luci/analysis/internal/tasks/taskspb"
	bqpb "go.chromium.org/luci/analysis/proto/bq"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	rdbpbutil "go.chromium.org/luci/resultdb/pbutil"
	rdbpb "go.chromium.org/luci/resultdb/proto/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// InsertClient defines an interface for inserting rows into BigQuery.
type InsertClient interface {
	// Insert inserts the given rows into BigQuery.
	Insert(ctx context.Context, rows []*bqpb.AntsTestResultRow) error
}

// Exporter provides methods to stream test verdicts into BigQuery.
type Exporter struct {
	client InsertClient
}

// NewExporter instantiates a new Exporter. The given client is used
// to insert rows into BigQuery.
func NewExporter(client InsertClient) *Exporter {
	return &Exporter{client: client}
}

// ExportOptions captures context which will be exported
// alongside the test verdicts.
type ExportOptions struct {
	Payload    *taskspb.IngestTestVerdicts
	Invocation *rdbpb.Invocation
}

// Export exports the given test verdicts to BigQuery.
func (e *Exporter) Export(ctx context.Context, testVariants []*rdbpb.TestVariant, opts ExportOptions) error {

	// Time to use as the insert time for all exported rows.
	// Timestamp all rows exported in one batch the same.
	insertTime := clock.Now(ctx)

	exportRow, err := prepareExportRow(testVariants, opts, insertTime)
	if err != nil {
		return errors.Annotate(err, "prepare row").Err()
	}

	if err := e.client.Insert(ctx, exportRow); err != nil {
		return errors.Annotate(err, "insert rows").Err()
	}
	return nil
}

// prepareExportRow prepares a BigQuery export row for a
// ResultDB test verdict.
func prepareExportRow(verdicts []*rdbpb.TestVariant, opts ExportOptions, insertTime time.Time) ([]*bqpb.AntsTestResultRow, error) {

	invocationID, err := rdbpbutil.ParseInvocationName(opts.Invocation.Name)
	if err != nil {
		return nil, errors.Annotate(err, "invalid invocation name %q", invocationID).Err()
	}
	// Initially allocate enough space for 2 result per run verdict,
	// slice will be re-sized if necessary.
	results := make([]*bqpb.AntsTestResultRow, 0, len(verdicts)*2)

	for _, tv := range verdicts {

		for _, trb := range tv.Results {
			tr := trb.Result

			testIdentifier := &bqpb.AntsTestResultRow_TestIdentifier{
				Module:           tr.TestIdStructured.ModuleName,
				ModuleParameters: []*bqpb.AntsTestResultRow_StringPair{},
				// TODO: compute the hash in AnTS way.
				ModuleParametersHash: "",
				TestClass:            fmt.Sprintf("%s.%s", tr.TestIdStructured.CoarseName, tr.TestIdStructured.FineName),
				ClassName:            tr.TestIdStructured.FineName,
				PackageName:          tr.TestIdStructured.CoarseName,
				Method:               tr.TestIdStructured.CaseName,
			}

			timing := &bqpb.AntsTestResultRow_Timing{
				CreationTimestamp: tr.StartTime.AsTime().Unix(),
				CompleteTimestamp: tr.StartTime.AsTime().Add(tr.Duration.AsDuration()).Unix(),
				CreationMonth:     tr.StartTime.AsTime().Format("2006-01"),
			}
			debugInfo := &bqpb.AntsTestResultRow_DebugInfo{
				ErrorMessage: tr.FailureReason.PrimaryErrorMessage,
			}
			results = append(results, &bqpb.AntsTestResultRow{
				BuildType:              bqpb.AntsTestResultRow_BUILD_TYPE_UNSPECIFIED,
				BuildId:                "",
				BuildProvider:          "",
				Branch:                 "",
				BuildTarget:            "",
				TestResultId:           tr.ResultId,
				WorkUnitId:             "",
				InvocationId:           invocationID,
				TestIdentifier:         testIdentifier,
				TestStatus:             convertToAnTSStatus(tr.Status),
				DebugInfo:              debugInfo,
				Timing:                 timing,
				Properties:             convertToAnTSStringPair(tr.Tags),
				Url:                    "",
				AttemptNumber:          0,
				RunNumber:              0,
				AggregationDetail:      nil,
				TestIdentifierHash:     "",
				TestIdentifierId:       "",
				TestDefinitionId:       "",
				FlakyTestCases:         0,
				ParentTestIdentifierId: "",
				Test:                   &bqpb.AntsTestResultRow_Test{},
				FlakyModules:           0,
				SkippedReason:          &bqpb.AntsTestResultRow_SkippedReason{},
				Hour:                   opts.Invocation.FinalizeTime.AsTime().Format(time.RFC3339),
				CompletionTime:         opts.Invocation.FinalizeTime,
				InsertTime:             timestamppb.New(insertTime),
			})
		}
	}
	return results, nil
}

func convertToAnTSStatus(status rdbpb.TestStatus) bqpb.AntsTestResultRow_TestStatus {
	switch status {
	case rdbpb.TestStatus_PASS:
		return bqpb.AntsTestResultRow_PASS
	case rdbpb.TestStatus_FAIL:
		return bqpb.AntsTestResultRow_FAIL
	case rdbpb.TestStatus_SKIP:
		return bqpb.AntsTestResultRow_TEST_SKIPPED
	default:
		return bqpb.AntsTestResultRow_TEST_STATUS_UNSPECIFIED
	}
}

func convertToAnTSStringPair(pairs []*rdbpb.StringPair) []*bqpb.AntsTestResultRow_StringPair {
	result := make([]*bqpb.AntsTestResultRow_StringPair, 0, len(pairs))
	for _, pair := range pairs {
		result = append(result, &bqpb.AntsTestResultRow_StringPair{
			Name:  pair.Key,
			Value: pair.Value,
		})
	}
	return result
}
