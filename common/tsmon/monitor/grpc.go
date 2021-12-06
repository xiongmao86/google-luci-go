// Copyright 2016 The LUCI Authors.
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

package monitor

import (
	"context"

	"google.golang.org/grpc"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/logging"
	pb "go.chromium.org/luci/common/tsmon/ts_mon_proto"
	"go.chromium.org/luci/common/tsmon/types"
)

type grpcMonitor struct {
	client pb.MonitoringServiceClient
}

// NewGRPCMonitor creates a new Monitor object that sends metric to
// a gRPC endpoint. The The gRPC connection should be authenticated
// as required.
func NewGRPCMonitor(ctx context.Context, conn *grpc.ClientConn) Monitor {
	return &grpcMonitor{pb.NewMonitoringServiceClient(conn)}
}

func (m *grpcMonitor) ChunkSize() int {
	return 500
}

func (m *grpcMonitor) Send(ctx context.Context, cells []types.Cell) (err error) {
	startTime := clock.Now(ctx)
	defer func() {
		if err == nil {
			logging.Debugf(ctx, "tsmon: sent %d cells in %s", len(cells), clock.Now(ctx).Sub(startTime))
		} else {
			logging.Errorf(ctx, "tsmon: failed to send some of %d cells - %s", len(cells), err)
		}
	}()

	// Don't waste time on serialization if we are already too late.
	if ctx.Err() != nil {
		return ctx.Err()
	}
	resp, err := m.client.Insert(ctx, &pb.MonitoringInsertRequest{
		Payload: &pb.MetricsPayload{
			MetricsCollection: SerializeCells(cells, startTime),
		},
	})
	if resp != nil {
		logging.Errorf(ctx, "resp: %s", resp.ResponseStatus)
	}
	return
}

func (m *grpcMonitor) Close() error {
	return nil
}
