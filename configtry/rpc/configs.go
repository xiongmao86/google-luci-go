package rpc

import (
	"context"

	"github.com/golang/protobuf/proto"

	"go.chromium.org/luci/common/logging"
	pb "go.chromium.org/luci/configtry/proto"
)

// Configs implements pb.ConfigsServer
type Configs struct {
	pb.UnimplementedConfigsServer
}

var _ pb.ConfigsServer = &Configs{}

func NewConfigs() pb.ConfigsServer {
	return &Configs{}
}

func commonPrelude(ctx context.Context, methodName string, req proto.Message) (context.Context, error) {
	//logging.Debugf(ctx, "%q called %q with request %s", auth.CurrentIdentity(ctx), methodName, proto.MarshalTextString(req))
	logging.Debugf(ctx, "Get a called to %s with request %s", methodName, proto.MarshalTextString(req))

	return ctx, nil
}
