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

package run

import (
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	apipb "go.chromium.org/luci/cv/api/v1"
)

func TestToAPIRunStatus(t *testing.T) {
	t.Parallel()

	Convey("ToAPIRunStatus works", t, func() {
		// ensure that all internal statuses have a corresponding status.
		visited := map[apipb.Run_Status]bool{}
		for _, val := range Status_value {
			So(func() { visited[ToAPIRunStatus(Status(val))] = true }, ShouldNotPanic)

		}
		// ensure that there is at least one internal status corresponding
		// to every API run status.
		for _, val := range apipb.Run_Status_value {
			So(visited[apipb.Run_Status(val)], ShouldBeTrue)
		}
	})
}
