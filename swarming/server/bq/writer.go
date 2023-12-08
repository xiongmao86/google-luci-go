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

package bq

import (
	"context"

	"cloud.google.com/go/bigquery/storage/apiv1/storagepb"
	"cloud.google.com/go/bigquery/storage/managedwriter"
	"go.chromium.org/luci/common/logging"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

type streamClient interface {
	appendRows(ctx context.Context, rows [][]byte) (*managedwriter.AppendResult, error)
	streamName() string
	finalize(ctx context.Context) error
}

type writeClient interface {
	getWriteStream(ctx context.Context, name string) (*storagepb.WriteStream, error)
	newStreamClient(ctx context.Context, tableID string, m *descriptorpb.DescriptorProto) (streamClient, error)
	batchCommitStream(ctx context.Context, tableID, writeStreamName string) error
}

// appendRowResult acts as an interface on top managedwriter.AppendResult so
// that it can be mocked in unit tests.
type appendRowResult interface {
	getResult(ctx context.Context) error
}

type appendResult struct {
	r *managedwriter.AppendResult
}

func (ar *appendResult) getResult(ctx context.Context) error {
	_, err := ar.r.GetResult(ctx)
	return err
}

func (c *bqWriter) getWriteStream(ctx context.Context, writeStreamName string) *storagepb.WriteStream {
	return c.getWriteStream(ctx, writeStreamName)
}

type managedWriteClient struct {
	client *managedwriter.Client
}

func (c *managedWriteClient) Init(ctx context.Context, projectID string) error {
	client, err := managedwriter.NewClient(ctx, projectID)
	if err != nil {
		return err
	}
	c.client = client
	return nil
}

func (c *managedWriteClient) getWriteStream(ctx context.Context, writeStreamName string) (*storagepb.WriteStream, error) {
	return c.client.GetWriteStream(ctx, &storagepb.GetWriteStreamRequest{
		Name: writeStreamName,
	})
}

func (c *managedWriteClient) newStreamClient(ctx context.Context, tableID string, m *descriptorpb.DescriptorProto) (streamClient, error) {
	stream, err := c.client.NewManagedStream(ctx, managedwriter.WithDestinationTable(tableID), managedwriter.WithSchemaDescriptor(m))
	if err != nil {
		return nil, err
	}
	return &managedStream{
		stream: stream,
	}, nil
}

func (c *managedWriteClient) batchCommitStream(ctx context.Context, tableID, writeStreamName string) error {
	_, err := c.client.BatchCommitWriteStreams(ctx, &storagepb.BatchCommitWriteStreamsRequest{
		Parent:       tableID,
		WriteStreams: []string{writeStreamName},
	})
	return err
}

type managedStream struct {
	stream *managedwriter.ManagedStream
}

func (s *managedStream) appendRows(ctx context.Context, rows [][]byte) (*managedwriter.AppendResult, error) {
	return s.stream.AppendRows(ctx, rows)
}

func (s *managedStream) streamName() string {
	return s.stream.StreamName()
}

func (s *managedStream) finalize(ctx context.Context) error {
	_, err := s.stream.Finalize(ctx)
	return err
}

// bqWriter is a stateful client which handles writes to bigquery.
// This object is intended to be used for single thread exports.
type bqWriter struct {
	// maxSizePerWrite is a configurable number of bytes per appendRows call
	// the maxium number of bytes allowed is 10_000_000 but this is configurable
	// for unit test purposes.
	maxSizePerWrite int
	client          writeClient
	stream          streamClient
	results         []appendRowResult
	tableID         string
}

// writeProtos will write msgs using stream . It will break up input into
// multiple AppendRows calls if it detects that the byte size of msgs will
// exceed the maximum number of bytes per AppendRows call.
// Each call to appendRows will add the managedwriter.AppendRowsResult to
// results of the bqWriter so that they can be remembered for later.
// As soon as the AppendRows is called on all of msgs this will exit.
// Each call is guaranteed to all at least 1 AppendRows call unless msgs is
// empty.
func (w *bqWriter) writeProtos(ctx context.Context, msgs []proto.Message) error {
	l := len(msgs)
	encoded := make([][]byte, l)
	logging.Infof(ctx, "Starting write of %d protos to writestream %s", l, w.stream.streamName())
	for i, msg := range msgs {
		b, err := proto.Marshal(msg)
		if err != nil {
			return err
		}
		encoded[i] = b
	}
	sz := 0
	s := 0
	write := func(i, j int) error {
		logging.Infof(ctx, "AppendRows for %d rows to writestream %s", j-i, w.stream.streamName())
		r, err := w.stream.appendRows(ctx, encoded[i:j])
		if err != nil {
			return err
		}
		w.results = append(w.results, &appendResult{r})
		return nil
	}
	for i, b := range encoded {
		sz += len(b)
		nxtSize := 0
		if i+1 < l {
			nxtSize = len(encoded[i+1])
		}
		if sz+nxtSize > w.maxSizePerWrite {
			err := write(s, i+1)
			if err != nil {
				return err
			}
			s = i + 1
			sz = 0
		}
		i += 1
	}
	if l-s > 0 {
		return write(s, l)
	}
	return nil
}

// finalize waits for all appendRows operations to complete, then calls finalize on the writeStream.
func (w *bqWriter) finalize(ctx context.Context) error {
	logging.Infof(ctx, "Waiting on %d appendRows to writestream %s", len(w.results), w.stream.streamName())
	for _, r := range w.results {
		err := r.getResult(ctx)
		if err != nil {
			return err
		}
	}
	logging.Infof(ctx, "Finalizing writestream %s", w.stream.streamName())
	return w.stream.finalize(ctx)
}

func (w *bqWriter) commit(ctx context.Context) error {
	logging.Infof(ctx, "Committing writestream %s", w.stream.streamName())
	return w.client.batchCommitStream(ctx, w.tableID, w.stream.streamName())
}
