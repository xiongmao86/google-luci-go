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

package database

import (
	"context"
	"testing"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/errors"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestMemory(t *testing.T) {
	t.Parallel()

	Convey("Memory", t, func() {
		ctx := context.Background()

		Convey("Tx", func() {
			m := &Memory{
				quotas: map[string]*Quota{
					"quota 1": {
						Name:      "quota 1",
						Resources: 1,
						Updated:   testclock.TestRecentTimeLocal,
					},
					"quota 2": {
						Name:      "quota 2",
						Resources: 2,
						Updated:   testclock.TestRecentTimeLocal,
					},
					"quota 3": {
						Name:      "quota 3",
						Resources: 3,
						Updated:   testclock.TestRecentTimeLocal,
					},
				},
			}

			Convey("error", func() {
				So(m.Tx(ctx, []string{"quota 1", "quota 3"}, func(ctx context.Context, p string, q *Quota) error {
					switch p {
					case "quota 3":
						q.Resources = 0
						return errors.New("error")
					default:
						q.Resources = 0
						return nil
					}
				}), ShouldErrLike, "error")

				So(m.quotas, ShouldResemble, map[string]*Quota{
					"quota 1": {
						Name:      "quota 1",
						Resources: 1,
						Updated:   testclock.TestRecentTimeLocal,
					},
					"quota 2": {
						Name:      "quota 2",
						Resources: 2,
						Updated:   testclock.TestRecentTimeLocal,
					},
					"quota 3": {
						Name:      "quota 3",
						Resources: 3,
						Updated:   testclock.TestRecentTimeLocal,
					},
				})
			})

			Convey("one", func() {
				So(m.Tx(ctx, []string{"quota 2"}, func(ctx context.Context, p string, q *Quota) error {
					q.Resources = 0
					return nil
				}), ShouldBeNil)

				So(m.quotas, ShouldResemble, map[string]*Quota{
					"quota 1": {
						Name:      "quota 1",
						Resources: 1,
						Updated:   testclock.TestRecentTimeLocal,
					},
					"quota 2": {
						Name:      "quota 2",
						Resources: 0,
						Updated:   testclock.TestRecentTimeLocal,
					},
					"quota 3": {
						Name:      "quota 3",
						Resources: 3,
						Updated:   testclock.TestRecentTimeLocal,
					},
				})
			})

			Convey("many", func() {
				So(m.Tx(ctx, []string{"quota 1", "quota 3"}, func(ctx context.Context, p string, q *Quota) error {
					q.Resources = 0
					return nil
				}), ShouldBeNil)

				So(m.quotas, ShouldResemble, map[string]*Quota{
					"quota 1": {
						Name:      "quota 1",
						Resources: 0,
						Updated:   testclock.TestRecentTimeLocal,
					},
					"quota 2": {
						Name:      "quota 2",
						Resources: 2,
						Updated:   testclock.TestRecentTimeLocal,
					},
					"quota 3": {
						Name:      "quota 3",
						Resources: 0,
						Updated:   testclock.TestRecentTimeLocal,
					},
				})
			})

			Convey("new", func() {
				So(m.Tx(ctx, []string{"quota 2", "quota 4"}, func(ctx context.Context, p string, q *Quota) error {
					switch p {
					case "quota 2":
						q.Resources = 0
					case "quota 4":
						q.Name = "quota 4"
						q.Resources = 4
						q.Updated = testclock.TestRecentTimeLocal
					}
					return nil
				}), ShouldBeNil)

				So(m.quotas, ShouldResemble, map[string]*Quota{
					"quota 1": {
						Name:      "quota 1",
						Resources: 1,
						Updated:   testclock.TestRecentTimeLocal,
					},
					"quota 2": {
						Name:      "quota 2",
						Resources: 0,
						Updated:   testclock.TestRecentTimeLocal,
					},
					"quota 3": {
						Name:      "quota 3",
						Resources: 3,
						Updated:   testclock.TestRecentTimeLocal,
					},
					"quota 4": {
						Name:      "quota 4",
						Resources: 4,
						Updated:   testclock.TestRecentTimeLocal,
					},
				})
			})

			Convey("rename", func() {
				So(m.Tx(ctx, []string{"quota 1"}, func(ctx context.Context, p string, q *Quota) error {
					q.Name = "quota 0"
					q.Resources = 0
					return nil
				}), ShouldErrLike, "callback attempted to rename")

				So(m.quotas, ShouldResemble, map[string]*Quota{
					"quota 1": {
						Name:      "quota 1",
						Resources: 1,
						Updated:   testclock.TestRecentTimeLocal,
					},
					"quota 2": {
						Name:      "quota 2",
						Resources: 2,
						Updated:   testclock.TestRecentTimeLocal,
					},
					"quota 3": {
						Name:      "quota 3",
						Resources: 3,
						Updated:   testclock.TestRecentTimeLocal,
					},
				})
			})

			Convey("rename new", func() {
				So(m.Tx(ctx, []string{"quota 4"}, func(ctx context.Context, p string, q *Quota) error {
					q.Name = "quota 0"
					q.Resources = 0
					return nil
				}), ShouldErrLike, "callback attempted to rename")

				So(m.quotas, ShouldResemble, map[string]*Quota{
					"quota 1": {
						Name:      "quota 1",
						Resources: 1,
						Updated:   testclock.TestRecentTimeLocal,
					},
					"quota 2": {
						Name:      "quota 2",
						Resources: 2,
						Updated:   testclock.TestRecentTimeLocal,
					},
					"quota 3": {
						Name:      "quota 3",
						Resources: 3,
						Updated:   testclock.TestRecentTimeLocal,
					},
				})
			})
		})
	})
}
