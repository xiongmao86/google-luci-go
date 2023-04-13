package rpc

import (
	"context"

	"github.com/golang/protobuf/proto"

	"go.chromium.org/luci/common/logging"
	pb "go.chromium.org/luci/configtry/proto"
)

func (c Configs) GetConfig(ctx context.Context, req *pb.GetConfigRequest) (*pb.Config, error) {
	logging.Debugf(ctx, "Get a GetConfigRequest: %s", proto.MarshalTextString(req))
	return &pb.Config{
		ConfigSet: "fake configset",
		Path:      "fake path",
	}, nil
}
