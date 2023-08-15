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

package cltriggerer

import (
	"context"
	"testing"

	gerritpb "go.chromium.org/luci/common/proto/gerrit"

	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/cv/internal/prjmanager"
	"go.chromium.org/luci/cv/internal/prjmanager/prjpb"
	"go.chromium.org/luci/gae/service/datastore"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestTriggerer(t *testing.T) {
	t.Parallel()

	const (
		lPrj  = "chromium"
		gHost = "chromium-review.googlesource.com"
	)

	Convey("Triggerer", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp(t)
		defer cancel()
		var clid int64

		addCL := func() *changelist.CL {
			clid++
			cl := &changelist.CL{
				ID:         common.CLID(clid),
				ExternalID: changelist.MustGobID(gHost, clid),
				Snapshot: &changelist.Snapshot{
					Kind: &changelist.Snapshot_Gerrit{
						Gerrit: &changelist.Gerrit{
							Host: gHost,
							Info: &gerritpb.ChangeInfo{
								Owner: &gerritpb.AccountInfo{
									Email: "foo@example.org",
								},
							},
						},
					},
				},
			}
			So(datastore.Put(ctx, cl), ShouldBeNil)
			return cl
		}
		_ = addCL
		fakeCLUpdater := clUpdaterMock{}
		pmNotifier := prjmanager.NewNotifier(ct.TQDispatcher)
		triggerer := New(pmNotifier, ct.GFactory(), &fakeCLUpdater)

		task := &prjpb.TriggerCLTask{LuciProject: lPrj}
		schedule := func() error {
			return datastore.RunInTransaction(ctx, func(tctx context.Context) error {
				return triggerer.Schedule(tctx, task)
			}, nil)
		}

		Convey("schedule works", func() {
			So(schedule(), ShouldBeNil)
			So(ct.TQ.Tasks(), ShouldHaveLength, 1)
			So(ct.TQ.Tasks()[0].Payload, ShouldResembleProto, task)
		})

		Convey("vote works", func() {
			/*cl := addCL()

			task.Clid = int64(cl.ID)
			So(schedule(), ShouldBeNil)
			ct.TQ.Run(ctx, tqtesting.StopAfterTask(prjpb.TriggerProjectCLTaskClass))
			So(ct.SucceededTQTasks, ShouldHaveLength, 1)
			So(ct.SucceededTQTasks[0].Payload, ShouldResembleProto, task)
			*/
			Convey("enqueues CLUpdate", func() {
			})
		})
	})
}

type clUpdaterMock struct {
	scheduledTasks []*changelist.UpdateCLTask
}

func (c *clUpdaterMock) Schedule(_ context.Context, task *changelist.UpdateCLTask) error {
	c.scheduledTasks = append(c.scheduledTasks, task)
	return nil
}
