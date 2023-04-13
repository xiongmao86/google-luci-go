package main

import (
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/gaeemulation"
	"go.chromium.org/luci/server/module"
	"go.chromium.org/luci/server/secrets"

	_ "go.chromium.org/luci/server/tq/txn/datastore"

	pb "go.chromium.org/luci/configtry/proto"
	"go.chromium.org/luci/configtry/rpc"
)

func main() {
	mods := []module.Module{
		//bqlog.NewModuleFromFlags(),
		//cfgmodule.NewModuleFromFlags(),
		//cron.NewModuleFromFlags(),
		gaeemulation.NewModuleFromFlags(),
		//gerritauth.NewModuleFromFlags(),
		//tq.NewModuleFromFlags(),
		//redisconn.NewModuleFromFlags(),
		secrets.NewModuleFromFlags(),
	}

	server.Main(nil, mods, func(srv *server.Server) error {
		logging.Infof(srv.Context, "reach to server.Main")

		pb.RegisterConfigsServer(srv, rpc.NewConfigs())
		logging.Infof(srv.Context, "pb.RegisterConfigsServer Done")
		logging.Infof(srv.Context, "[MyDebug3] all srv.options info : %+v", srv.Options)

		return nil
	})
}
