// Copyright 2025 The LUCI Authors.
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

package sdlogger

import (
	"context"
	"math/rand/v2"
	"testing"
	"time"

	"go.chromium.org/luci/common/errors"
)

func TestReporter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	reporter, err := ReporterParams{}.MakeReporter(ctx)
	if err != nil {
		t.Errorf("unexpected error: %s", err)
	}

	for i := 0; i < 100; i++ {
		go func() {
			time.Sleep(time.Duration(rand.Int32N(20)))
			reporter.ReportHighLevelEntry(Entry{
				Error: errors.New("hi"),
			})
		}()
	}
	reporter.Close()
}
