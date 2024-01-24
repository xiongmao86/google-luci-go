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

package retention

import (
	"context"

	"go.chromium.org/luci/server/cron"
	"go.chromium.org/luci/server/tq"
)

// RegisterCron registers cron job for data retention.
func RegisterCron(tqd *tq.Dispatcher) {
	registerWipeoutRunTask(tqd)
	cron.RegisterHandler("data-retention", func(ctx context.Context) error {
		runs, err := findRunsToWipeout(ctx)
		if err != nil {
			return err
		}
		if err := scheduleWipeoutRunTasks(ctx, tqd, runs); err != nil {
			return err
		}
		return nil
	})
}
