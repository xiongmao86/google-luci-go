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
	sppb "cloud.google.com/go/spanner/apiv1/spannerpb"
	"github.com/golang/protobuf/descriptor"
	desc "github.com/golang/protobuf/protoc-gen-go/descriptor"

	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/bq"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/server/auth/realms"
	"go.chromium.org/luci/server/span"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/resultdb/bqutil"
	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/invocations/graph"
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

func (i *invocationRowInput) row() proto.Message {
	inv := i.inv
	project, realm := realms.Split(inv.Realm)
	propertiesJSON, err := bqutil.MarshalStructPB(inv.Properties)
	if err != nil {
		panic(errors.Annotate(err, "marshal properties").Err())
	}
	extendedPropertiesJSON, err := bqutil.MarshalStringStructPBMap(inv.ExtendedProperties)
	if err != nil {
		panic(errors.Annotate(err, "marshal extended_properties").Err())
	}

	return &bqpb.InvocationRow{
		Project:             project,
		Realm:               realm,
		Id:                  string(invocations.MustParseName(inv.Name)),
		CreateTime:          inv.CreateTime,
		Tags:                inv.Tags,
		FinalizeTime:        inv.FinalizeTime,
		IncludedInvocations: inv.IncludedInvocations,
		IsExportRoot:        inv.IsExportRoot,
		ProducerResource:    inv.ProducerResource,
		Properties:          propertiesJSON,
		ExtendedProperties:  extendedPropertiesJSON,
		PartitionTime:       inv.CreateTime,
	}
}

func (i *invocationRowInput) id() []byte {
	return []byte(i.inv.Name)
}

func (b *bqExporter) queryInvocations(
	ctx context.Context,
	reachableInvs graph.ReachableInvocations,
	exported *pb.Invocation,
	batchC chan []rowInput) error {
	invocationIds, err := reachableInvs.IDSet()
	if err != nil {
		return err
	}
	invMap, err := invocations.ReadBatch(ctx, invocationIds)
	if err != nil {
		return err
	}
	rows := make([]rowInput, 0, b.MaxBatchRowCount)
	batchSize := 0 // Estimated size of rows in bytes.
	rowCount := 0
	for _, inv := range invMap {
		rows = append(rows, &invocationRowInput{
			inv: inv,
		})
		batchSize += proto.Size(inv)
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
// invocation ID in Spanner then exports them to BigQuery
// project "luci-resultdb", dataset "internal", table "invocations"
func (b *bqExporter) exportInvocationToBigQuery(ctx context.Context, invID invocations.ID) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	ctx = span.ModifyRequestOptions(ctx, func(opts *span.RequestOptions) {
		opts.Priority = sppb.RequestOptions_PRIORITY_MEDIUM
		opts.Tag = "bqexporter"
	})

	luciProject, err := getLUCIProject(ctx, invID)
	if err != nil {
		return err
	}
	ctx = span.ModifyRequestOptions(ctx, func(opts *span.RequestOptions) {
		opts.Tag = "bqexporter,proj=" + luciProject
	})

	client, err := getBQClient(ctx, luciProject, "luci-resultdb")
	if err != nil {
		return errors.Annotate(err, "new bq client").Err()
	}
	defer client.Close()

	table := client.Dataset("internal").Table("invocations")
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

	ctx, cancel = span.ReadOnlyTransaction(ctx)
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
					logging.Errorf(ctx, "failed to insert row for %s: %s", invRow.Id, err[i].Error())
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
