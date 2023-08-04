// Copyright 2023 The LUCI Authors.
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

package remote

import (
	"context"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/retry"
	pb "go.chromium.org/luci/config_service/proto"
	"go.chromium.org/luci/grpc/grpcmon"
	"go.chromium.org/luci/server/auth"

	"go.chromium.org/luci/config"
)

// NewV2 returns an implementation of the config Interface which talks to the
// real Luci-config service v2.
func NewV2(ctx context.Context, host string) (config.Interface, error) {
	creds, err := auth.GetPerRPCCredentials(ctx,
		auth.AsSelf,
		auth.WithIDTokenAudience("https://"+host),
	)
	if err != nil {
		return nil, errors.Annotate(err, "failed to get credentials to access %s", host).Err()
	}
	conn, err := grpc.DialContext(ctx, host+":443",
		grpc.WithTransportCredentials(credentials.NewTLS(nil)),
		grpc.WithPerRPCCredentials(creds),
		grpc.WithStatsHandler(&grpcmon.ClientRPCStatsMonitor{}),
		grpc.WithUnaryInterceptor(otelgrpc.UnaryClientInterceptor()),
		grpc.WithStreamInterceptor(otelgrpc.StreamClientInterceptor()),
	)
	if err != nil {
		return nil, errors.Annotate(err, "cannot dial to %s", host).Err()
	}
	return &remoteV2Impl{
		conn:   conn,
		client: pb.NewConfigsClient(conn),
	}, nil
}

var _ config.Interface = &remoteV2Impl{}

// remoteV2Impl implements config.Interface and will make gRPC calls to Config
// Service V2.
type remoteV2Impl struct {
	conn   *grpc.ClientConn
	client pb.ConfigsClient
}

func (r *remoteV2Impl) GetConfig(ctx context.Context, configSet config.Set, path string, metaOnly bool) (*config.Config, error) {
	req := &pb.GetConfigRequest{
		ConfigSet: string(configSet),
		Path:      path,
	}
	var res *pb.Config
	err := callGRPC(ctx, func(ctx context.Context) (err error) {
		res, err = r.client.GetConfig(ctx, req)
		return err
	})
	switch {
	case status.Code(err) == codes.NotFound:
		return nil, config.ErrNoConfig
	case err != nil:
		return nil, err
	}
	return nil, errors.New("Hasn't implemented yet. Please don't point to Luci-Config v2 service")
}

func (r *remoteV2Impl) GetProjectConfigs(ctx context.Context, path string, metaOnly bool) ([]config.Config, error) {
	return nil, errors.New("Hasn't implemented yet. Please don't point to Luci-Config v2 service")
}

func (r *remoteV2Impl) GetProjects(ctx context.Context) ([]config.Project, error) {
	return nil, errors.New("Hasn't implemented yet. Please don't point to Luci-Config v2 service")
}

func (r *remoteV2Impl) ListFiles(ctx context.Context, configSet config.Set) ([]string, error) {
	return nil, errors.New("Hasn't implemented yet. Please don't point to Luci-Config v2 service")
}

func (r *remoteV2Impl) Close() error {
	if r == nil || r.conn == nil {
		return nil
	}
	return r.conn.Close()
}

func callGRPC(ctx context.Context, cb func(context.Context) error) error {
	return retry.Retry(ctx, grpcRetryFactory, func() (err error) {
		ctx, cancel := context.WithTimeout(ctx, 1*time.Minute)
		defer cancel()
		return cb(ctx)
	}, nil)
}

type grpcRetryIterator struct {
	inner          retry.Iterator
	retryableCodes []codes.Code
}

func (i *grpcRetryIterator) Next(ctx context.Context, err error) time.Duration {
	switch s, ok := status.FromError(err); {
	case !ok:
		return retry.Stop
	default:
		for _, c := range i.retryableCodes {
			if s.Code() == c {
				return i.inner.Next(ctx, err)
			}
		}
		return retry.Stop
	}
}

var grpcRetryFactory retry.Factory = func() retry.Iterator {
	return &grpcRetryIterator{
		inner: &retry.ExponentialBackoff{
			Limited: retry.Limited{
				Delay:   100 * time.Millisecond,
				Retries: 5,
			},
			Multiplier: 2,
		},
		retryableCodes: []codes.Code{codes.Unavailable, codes.Internal, codes.Unknown},
	}
}
