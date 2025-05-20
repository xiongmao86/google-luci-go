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

package exporter

import (
	"context"
	"regexp"

	bqpb "go.chromium.org/luci/analysis/proto/bq/legacy"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/resultdb/pbutil"
	rdbpb "go.chromium.org/luci/resultdb/proto/v1"
)

// InsertClient defines an interface for inserting rows into BigQuery.
type InsertClient interface {
	// Insert inserts the given rows into BigQuery.
	Insert(ctx context.Context, rows *bqpb.AntsInvocationRow) error
}

// Exporter provides methods to stream test results into BigQuery.
type Exporter struct {
	client InsertClient
}

// NewExporter instantiates a new Exporter. The given client is used
// to insert rows into BigQuery.
func NewExporter(client InsertClient) *Exporter {
	return &Exporter{client: client}
}

// antsInvocationIDRe is used to extract the numeric part of an AnTS invocation ID.
var antsInvocationIDRe = regexp.MustCompile(`^ants-i(\d+)$`)

// Export exports the given test results to BigQuery.
func (e *Exporter) Export(ctx context.Context, inv *rdbpb.Invocation) error {
	shortInvID, err := pbutil.ParseInvocationName(inv.Name)
	if err != nil {
		return errors.Annotate(err, "parse invocation name").Err()
	}

	// Timing
	timing := &bqpb.Timing{}
	populatedTiming := false
	if inv.CreateTime != nil {
		timing.CreationTimestamp = inv.CreateTime.AsTime().Unix()
		populatedTiming = true
	}
	if inv.FinalizeTime != nil {
		timing.CompleteTimestamp = inv.FinalizeTime.AsTime().Unix()
		populatedTiming = true
	}
	if populatedTiming {
		exportRow.Timing = timing
	}

	exportRow := &bqpb.AntsInvocationRow{
		BuildId:      shortInvID,
		InvocationId: shortInvID,
		// Initialize other fields to their zero values or nil where appropriate.
		SchedulerState:   bqpb.SchedulerState_SCHEDULER_STATE_UNSPECIFIED,
		Test:             nil,
		Properties:       nil,
		TestLabels:       nil,
		PrimaryBuild:     nil,
		ExtraBuilds:      nil,
		Timing:           nil,
		Runner:           "",
		Scheduler:        "",
		Summary:          "",
		Trigger:          "",
		Users:            nil,
		Tags:             nil,
		TestDefinitionId: "",
	}

	if err := e.client.Insert(ctx, exportRow); err != nil {
		return errors.Annotate(err, "insert rows").Err()
	}
	return nil
}

func TryExtractAntsInvocationID() (string, bool) {
	matches := antsInvocationIDRe.FindStringSubmatch(parsedInvID)
	if len(matches) < 2 {
		return "", false
	}
	// Capitalize 'i' and use the numeric part.
	antsFormattedInvID := "I" + matches[1]
	return antsFormattedInvID, true
}
