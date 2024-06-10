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

package bqexporter

import (
	"context"
	"time"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/spanner"
	"github.com/golang/protobuf/descriptor"
	desc "github.com/golang/protobuf/protoc-gen-go/descriptor"

	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/bq"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/span"

	"go.chromium.org/luci/resultdb/bqutil"
	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/invocations/graph"
	"go.chromium.org/luci/resultdb/internal/spanutil"
	"go.chromium.org/luci/resultdb/pbutil"
	bqpb "go.chromium.org/luci/resultdb/proto/bq"
	pb "go.chromium.org/luci/resultdb/proto/v1"
)

var invocationRowSchema bigquery.Schema

const invocationRowMessage = "luci.resultdb.bq.InvocationRow"

func init() {
	var err error
	if invocationRowSchema, err = generateInvocationRowSchema(); err != nil {
		panic(err)
	}
}

func generateInvocationRowSchema() (schema bigquery.Schema, err error) {
	fd, _ := descriptor.MessageDescriptorProto(&bqpb.InvocationRow{})
	fdsp, _ := descriptor.MessageDescriptorProto(&pb.StringPair{})
	fdset := &desc.FileDescriptorSet{File: []*desc.FileDescriptorProto{fd, fdsp}}
	return bqutil.GenerateSchema(fdset, invocationRowMessage)
}

// invocationRowInput is information required to generate an invocation BigQuery row.
type invocationRowInput struct {
	inv *pb.Invocation
}

func (i *invocationtRowInput) row() proto.Message {

	ret := &bqpb.InvocationRow{
		Id: string(invocations.MustParseName(inv.Name)),
		CreateTime: inv.CreateTime,
		Tags: inv.Tags,
		FinalizeTime: inv.FinalizeTime,
		IncludedInvocations: inv.IncludedInvocations,
		IsExportRoot: inv.IsExportRoot,
		ProducerResource: inv.ProducerResource,
		Properties: inv.Properties,
		ExtendedProperties: inv.ExtendedProperties,
		PartitionTime: inv.CreateTime,
	}

	return ret
}

func (i *invocationtRowInput) id() []byte {
	return []byte(inv.Name)
}

func (b *bqExporter) queryInvocations(
	ctx context.Context,
	reachableInvs graph.ReachableInvocations,
	exported *pb.Invocation,
	batchC chan []rowInput) error {
	invMap, err := invocations.ReadBatch(ctx, ReachableInvocations)
	if err != nil {
		return err
	}
	rows := make([]rowInput, 0, b.MaxBatchRowCount)
	batchSize := 0 // Estimated size of rows in bytes.
	rowCount := 0
	now := clock.Now(ctx).UTC()
	for _, inv := range invMap {
		rows = append(rows, &invocationRowInput{
			inv: inv,
		})
		batchSize += proto.Size(tr)
		rowCount++
		if len(rows) >= b.MaxBatchRowCount || batchSize >= b.MaxBatchSizeApprox {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case batchC <- rows:
			}
			rows = make([]rowInput, 0, b.MaxBatchRowCount)
			batchSize = 0
		}
	}

	if len(rows) > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case batchC <- rows:
		}
	}
	return nil
}

// exportInvocationToBigQuery queries all reachable invocations from an
// invocation ID in Spanner then exports them to BigQuery.
func (b *bqExporter) exportInvocationToBigQuery(ctx context.Context, invID invocations.ID) error {
	ctx, table, err := getContextAndBQTable(ctx, invID, "luci-resultdb", "internal", "invocations")
	if err != nil {
		return err
	}
	ins := table.Inserter()

	// Invocations are partitioned by partition_time.
	tableMetadata := &bigquery.TableMetadata{
		Schema: invocationRowSchema.Relax(),
		TimePartitioning: &bigquery.TimePartitioning{
			Field:      "partition_time",
			Expiration: partitionExpirationTime,
		},
	}
	if err := schemaApplyer.EnsureTable(ctx, table, tableMetadata); err != nil {
		if !transient.Tag.In(err) {
			err = tq.Fatal.Apply(err)
		}
		return errors.Annotate(err, "ensure invocations bq table").Err()
	}
	ctx, cancel := span.ReadOnlyTransaction(ctx)
	defer cancel()

	exported, err := invocations.Read(ctx, invID)
	if err != nil {
		return errors.Annotate(err, "error reading invocation").Err()
	}
	if exported.State != pb.Invocation_FINALIZED {
		return errors.Reason("%s is not finalized yet", invID.Name()).Err()
	}
	invs, err := graph.Reachable(ctx, invocations.NewIDSet(invID))
	if err != nil {
		return errors.Annotate(err, "querying reachable invocations").Err()
	}
	// Query invocations in batches of invocations.
	for _, batch := range invs.Batches() {
		// Within each batch of invocations, batch the querying of
		// invocations and export to BigQuery.
		batchC := make(chan []rowInput)

		// Batch exports rows to BigQuery.
		eg, ctx := errgroup.WithContext(ctx)

		eg.Go(func() error {
			return b.batchExportRows(ctx, ins, batchC, func(ctx context.Context, err bigquery.PutMultiError, rows []*bq.Row) {
				// Print up to 10 errors.
				for i := 0; i < 10 && i < len(err); i++ {
					invRow := rows[err[i].RowIndex].Message.(*bqpb.InvocationRow)
					logging.Errorf(ctx, "failed to insert row for %s: %s", invRow.name, err[i].Error())
				}
				if len(err) > 10 {
					logging.Errorf(ctx, "%d more row insertions failed", len(err)-10)
				}
			})
		})

		eg.Go(func() error {
			defer close(batchC)
			return b.queryInvocations(ctx, batch, exported, batchC)
		})

		if err := eg.Wait(); err != nil {
			return errors.Annotate(err, "exporting batch").Err()
		}
	}
	return nil
}
