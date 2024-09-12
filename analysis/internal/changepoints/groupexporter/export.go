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

package groupexporter

import (
	"context"
	"fmt"
	"time"

	"go.chromium.org/luci/analysis/internal/changepoints"
	bqpb "go.chromium.org/luci/analysis/proto/bq"
	pb "go.chromium.org/luci/analysis/proto/v1"
	"go.chromium.org/luci/common/errors"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// InsertClient defines an interface for inserting rows into BigQuery.
type InsertClient interface {
	// Insert inserts the given rows into BigQuery.
	Insert(ctx context.Context, rows []*bqpb.GroupedChangepointRow) error
}

// Exporter provides methods to stream test results to BigQuery.
type Exporter struct {
	client InsertClient
}

// NewExporter instantiates a new Exporter. The given client is used
// to insert rows into BigQuery.
func NewExporter(client InsertClient) *Exporter {
	return &Exporter{client: client}
}

// Export exports the test results in the given run verdicts to BigQuery.
func (e *Exporter) Export(ctx context.Context, groups [][]*changepoints.ChangepointRow, version time.Time) error {
	rows, err := prepareExportRows(groups, version)
	if err != nil {
		return errors.Annotate(err, "prepare rows").Err()
	}

	err = e.client.Insert(ctx, rows)
	if err != nil {
		return errors.Annotate(err, "insert rows").Err()
	}
	return nil
}

// prepareExportRows prepares BigQuery export rows for a
// ResultDB run verdicts.
func prepareExportRows(groups [][]*changepoints.ChangepointRow, version time.Time) ([]*bqpb.GroupedChangepointRow, error) {
	rows := make([]*bqpb.GroupedChangepointRow, 0)
	for _, g := range groups {

		groupKey := changepointGroupKey(g)
		for _, r := range g {
			row := &bqpb.GroupedChangepointRow{
				Project:     r.Project,
				TestId:      r.TestID,
				VariantHash: r.VariantHash,
				RefHash:     r.RefHash,
				Variant:     r.Variant.JSONVal,
				Ref: &pb.SourceRef{
					System: &pb.SourceRef_Gitiles{
						Gitiles: &pb.GitilesRef{
							Host:    r.Ref.Gitiles.Host.String(),
							Project: r.Ref.Gitiles.Project.String(),
							Ref:     r.Ref.Gitiles.Ref.String(),
						},
					},
				},
				UnexpectedVerdictRate:         r.UnexpectedVerdictRateAfter,
				PreviousUnexpectedVerdictRate: r.UnexpectedVerdictRateBefore,
				PreviousNominalEndPosition:    r.PreviousNominalEndPosition,
				StartPosition:                 r.NominalStartPosition,
				StartPositionLowerBound_99Th:  r.LowerBound99th,
				StartPositionUpperBound_99Th:  r.UpperBound99th,
				StartHour:                     timestamppb.New(r.StartHour),
				StartHourWeek:                 timestamppb.New(startOfWeek(r.StartHour, time.Sunday)),
				TestIdNum:                     r.TestIDNum,
				GroupId:                       groupKey,
				Version:                       timestamppb.New(version),
			}
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func changepointGroupKey(cps []*changepoints.ChangepointRow) string {
	minimum := cps[0]
	for _, cp := range cps {
		if changepoints.CompareTestVariantBranchChangepoint(cp, minimum) {
			minimum = cp
		}
	}
	return ChangepointKey(minimum)
}

func ChangepointKey(cp *changepoints.ChangepointRow) string {
	return fmt.Sprintf("%s-%s-%s-%s-%d", cp.Project, cp.TestID, cp.VariantHash, cp.RefHash, cp.NominalStartPosition)
}

// StartOfWeek returns the start of the week for the given time.
// Week starts on Monday.
func startOfWeek(t time.Time, startDay time.Weekday) time.Time {
	// Get the current day of the week
	weekday := t.Weekday()

	// Calculate the number of days to subtract to get to the start of the week
	daysToSubtract := (int(weekday) - int(startDay) + 7) % 7

	// Subtract the days and set the time to midnight
	startOfWeek := t.UTC().Add(-time.Duration(daysToSubtract) * 24 * time.Hour)
	startOfWeek = time.Date(
		startOfWeek.Year(),
		startOfWeek.Month(),
		startOfWeek.Day(),
		0, 0, 0, 0,
		time.UTC,
	)

	return startOfWeek
}
