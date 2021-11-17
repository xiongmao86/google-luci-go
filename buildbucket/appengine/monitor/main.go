// Copyright 2021 The LUCI Authors.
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

// Package main is the main entry point for the app.
package main

import (
	"context"

	"go.chromium.org/luci/common/errors"
	tsmoncommon "go.chromium.org/luci/common/tsmon"
	"go.chromium.org/luci/common/tsmon/target"

	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/cron"
	"go.chromium.org/luci/server/gaeemulation"
	"go.chromium.org/luci/server/module"
	"go.chromium.org/luci/server/secrets"
	"go.chromium.org/luci/server/tsmon"

	// TODO(crbug/1242998): Remove once safe get becomes datastore default.
	_ "go.chromium.org/luci/gae/service/datastore/crbug1242998safeget"

	"go.chromium.org/luci/buildbucket/appengine/internal/metrics"
)

func newMonitorState(s *server.Server) (context.Context, *tsmon.State) {
	defTarget := tsmoncommon.GetState(s.Context).Store().DefaultTarget().(*target.Task)
	monState := &tsmon.State{
		Settings: &tsmon.Settings{
			Enabled:         true,
			ProdXAccount:    s.Options.TsMonAccount,
			FlushTimeoutSec: 15,
			// srv.state.FlushPeriodically will report the runtimestats.
			ReportRuntimeStats: false,
		},
		Target: func(_ context.Context) target.Task {
			return *defTarget
		},
	}
	monCtx := tsmoncommon.WithState(s.Context, tsmoncommon.NewState())
	monState.Activate(monCtx)
	return monCtx, monState
}

func main() {
	mods := []module.Module{
		cron.NewModuleFromFlags(),
		gaeemulation.NewModuleFromFlags(),
		secrets.NewModuleFromFlags(),
	}

	server.Main(nil, mods, func(srv *server.Server) error {
		// There will be 2 tsmon states.
		//
		// (1) srv.state
		// This is created by server package, and all the data for the common
		// metrics will be stored via this state. This will also auto-flush
		// the stored values, as configured in settings.
		//
		// (2) monState
		// This is to be used for the aggregate metrics computed inside
		// the cron handler. It doesn't auto-flush the store data.
		// Instead, the cron handler manually flushes the computed data
		// at the end of each cron session.
		monCtx, monState := newMonitorState(srv)
		cron.RegisterHandler("report_builder_metrics", func(_ context.Context) error {
			o := srv.Options
			if err := metrics.ReportBuilderMetrics(monCtx, o.TsMonServiceName, o.TsMonJobName, o.Hostname); err != nil {
				return errors.Annotate(err, "Computing builder metrics").Err()
			}
			if err := monState.FlushNow(monCtx); err != nil {
				return errors.Annotate(err, "Flushing builder metrics").Err()
			}
			return nil
		})

		return nil
	})
}
