// Copyright 2022 The LUCI Authors.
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

package compilelog

import (
	"context"
	"testing"

	"github.com/golang/mock/gomock"

	bbpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/gae/impl/memory"

	"go.chromium.org/luci/bisection/internal/buildbucket"
	"go.chromium.org/luci/bisection/internal/logdog"
	"go.chromium.org/luci/bisection/model"
)

func TestGetCompileLogs(t *testing.T) {
	t.Parallel()
	c := memory.Use(context.Background())

	// Setup mock
	ctl := gomock.NewController(t)
	defer ctl.Finish()
	mc := buildbucket.NewMockedClient(c, ctl)
	c = mc.Ctx
	c = logdog.MockClientContext(c, map[string]string{
		"https://logs.chromium.org/logs/ninja_log":  "ninja_log",
		"https://logs.chromium.org/logs/stdout_log": "stdout_log",
	})
	res := &bbpb.Build{
		Steps: []*bbpb.Step{
			{
				Name: "compile",
				Logs: []*bbpb.Log{
					{
						Name:    "json.output[failure_summary]",
						ViewUrl: "https://logs.chromium.org/logs/ninja_log",
					},
					{
						Name:    "stdout",
						ViewUrl: "https://logs.chromium.org/logs/stdout_log",
					},
				},
			},
		},
	}
	mc.Client.EXPECT().GetBuild(gomock.Any(), gomock.Any(), gomock.Any()).Return(res, nil).AnyTimes()

	ftt.Run("GetCompileLog", t, func(t *ftt.Test) {
		failureSummaryLog := `ERROR Unresolved dependencies.
//components/safe_browsing/content/browser/download:download_stats(//build/toolchain/android:android_clang_arm)
  needs //components/safe_browsing/content/common:file_type_policies(//build/toolchain/android:android_clang_arm)
//components/safe_browsing/content/browser/download:unittests(//build/toolchain/android:android_clang_arm)
  needs //components/safe_browsing/content/common:file_type_policies(//build/toolchain/android:android_clang_arm)`

		c = logdog.MockClientContext(c, map[string]string{
			"https://logs.chromium.org/logs/ninja_log":  failureSummaryLog,
			"https://logs.chromium.org/logs/stdout_log": "stdout_log",
		})
		logs, err := GetCompileLogs(c, 12345)
		assert.Loosely(t, err, should.BeNil)
		assert.Loosely(t, *logs, should.Match(model.CompileLogs{
			FailureSummaryLog: failureSummaryLog,
			StdOutLog:         "stdout_log",
		}))
	})
	ftt.Run("GetCompileLog failed", t, func(t *ftt.Test) {
		c = logdog.MockClientContext(c, map[string]string{})
		_, err := GetCompileLogs(c, 12345)
		assert.Loosely(t, err, should.NotBeNil)
	})
}
