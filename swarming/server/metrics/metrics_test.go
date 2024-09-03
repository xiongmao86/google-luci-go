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

package metrics

import (
	"context"
	"testing"
	"time"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/data/strpair"
	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/common/tsmon"
	"go.chromium.org/luci/common/tsmon/distribution"
	"go.chromium.org/luci/gae/service/datastore"

	apipb "go.chromium.org/luci/swarming/proto/api_v2"
	"go.chromium.org/luci/swarming/server/model"
)

func TestGetSpecName(t *testing.T) {
	t.Parallel()

	ftt.Run("from spec_name", t, func(t *ftt.Test) {
		tags := strpair.ParseMap([]string{"spec_name:spec_name"})
		assert.Loosely(t, getSpecName(tags), should.Equal("spec_name"))
	})

	ftt.Run("from buildername", t, func(t *ftt.Test) {
		t.Run("only buildername", func(t *ftt.Test) {
			tags := strpair.ParseMap([]string{"buildername:test_builder"})
			assert.Loosely(t, getSpecName(tags), should.Equal("test_builder"))
		})
		t.Run("only experimental", func(t *ftt.Test) {
			tags := strpair.ParseMap([]string{"build_is_experimental:true"})
			assert.Loosely(t, getSpecName(tags), should.Equal(":experimental"))
		})
		t.Run("full", func(t *ftt.Test) {
			tags := strpair.ParseMap([]string{"buildername:test_builder", "build_is_experimental:true"})
			assert.Loosely(t, getSpecName(tags), should.Equal("test_builder:experimental"))
		})
	})

	ftt.Run("from terminate", t, func(t *ftt.Test) {
		tags := strpair.ParseMap([]string{"terminate:1"})
		assert.Loosely(t, getSpecName(tags), should.Equal("swarming:terminate"))
	})

	ftt.Run("empty spec", t, func(t *ftt.Test) {
		tags := strpair.ParseMap([]string{"random_k:random_v"})
		assert.Loosely(t, getSpecName(tags), should.Equal(""))
	})
}

func TestOnTaskStatusChangeSchedulerLatency(t *testing.T) {
	t.Parallel()

	now := testclock.TestRecentTimeUTC
	ctx, _ := testclock.UseTime(context.Background(), now)
	ctx, _ = tsmon.WithDummyInMemory(ctx)
	globalStore := tsmon.Store(ctx)
	trs := &model.TaskResultSummary{
		TaskResultCommon: model.TaskResultCommon{
			State:   apipb.TaskState_COMPLETED,
			Started: datastore.NewIndexedNullable(now.Add(-1 * time.Hour)),
		},
		Created: now.Add(-2 * time.Hour),
		Tags:    []string{"spec_name:spec_name", "pool:test_pool", "device_type:wobblyeye"},
	}
	OnTaskStatusChangeSchedulerLatency(ctx, trs)
	val := globalStore.Get(ctx, TaskStatusChangeSchedulerLatency, time.Time{}, []any{"test_pool", "spec_name", "COMPLETED", "wobblyeye"})
	// task result's start time - create time
	assert.Loosely(t, val.(*distribution.Distribution).Sum(), should.Equal(float64(time.Hour.Milliseconds())))
}
