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
	"google.golang.org/protobuf/types/descriptorpb"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/gae/impl/memory"
)

func setup() (context.Context, testclock.TestClock) {
	ctx, tc := testclock.UseTime(context.Background(), testclock.TestRecentTimeUTC)
	ctx = memory.Use(ctx)
	return ctx, tc
}

type mockStreamClient struct {
	streamNameMock string
	appendCalls    int
	appendRowsMock func(ctx context.Context, rows [][]byte) (*managedwriter.AppendResult, error)
	nameCalls      int
	finalizeCalls  int
	finalizeMock   func(ctx context.Context) error
}

func (s *mockStreamClient) appendRows(ctx context.Context, rows [][]byte) (*managedwriter.AppendResult, error) {
	s.appendCalls += 1
	return s.appendRowsMock(ctx, rows)
}

func (s *mockStreamClient) streamName() string {
	return s.streamNameMock
}

func (s *mockStreamClient) finalize(ctx context.Context) error {
	s.finalizeCalls += 1
	return s.finalizeMock(ctx)
}

type mockWriterAPIClient struct {
	getWriteStreamMock    func(ctx context.Context, name string) (*storagepb.WriteStream, error)
	newStreamClientMock   func(ctx context.Context, tableID string, m *descriptorpb.DescriptorProto) (streamClient, error)
	batchCommitStreamMock func(ctx context.Context, tableID, writeStreamName string) error
}

func (c *mockWriterAPIClient) getWriteStream(ctx context.Context, name string) (*storagepb.WriteStream, error) {
	return c.getWriteStreamMock(ctx, name)
}

func (c *mockWriterAPIClient) newStreamClient(ctx context.Context, tableID string, m *descriptorpb.DescriptorProto) (streamClient, error) {
	return c.newStreamClientMock(ctx, tableID, m)
}

func (c *mockWriterAPIClient) batchCommitStream(ctx context.Context, tableID, writeStreamName string) error {
	return c.batchCommitStreamMock(ctx, tableID, writeStreamName)
}

type mockAppendRowResult struct {
	ready chan struct{}
	err   error
}

func (m *mockAppendRowResult) getResult(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-m.ready:
		return m.err
	}
}
