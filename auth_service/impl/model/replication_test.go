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

package model

import (
	"context"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
)

func TestGetAuthDBSnapshot(t *testing.T) {
	t.Parallel()
	Convey("Requesting snapshot for id: 1829", t, func() {
		c := memory.Use(context.Background())
		snap := &AuthDBSnapshot{ID: 1829}

		err := datastore.Get(c, snap)
		So(err, ShouldEqual, datastore.ErrNoSuchEntity)

		err = datastore.Put(c, &AuthDBSnapshot{
			ID: 1829,
		})
		So(err, ShouldBeNil)

		err = datastore.Get(c, snap)
		So(err, ShouldBeNil)

		// Test if GetAuthDBSnapshot can retrieve Snapshot
		snapshot, err := GetAuthDBSnapshot(c, 1829)
		So(err, ShouldBeNil)
		So(snapshot, ShouldResemble, &AuthDBSnapshot{
			ID: 1829,
		})
	})
}

func TestGetAuthDBSnapshotLatest(t *testing.T) {
	t.Parallel()
	Convey("Retrieving AuthDBSnapshotLatest", t, func() {
		c := memory.Use(context.Background())
		latest := &AuthDBSnapshotLatest{
			AuthDBRev: 1,
		}

		err := datastore.Get(c, latest)
		So(err, ShouldEqual, datastore.ErrNoSuchEntity)

		err = datastore.Put(c, latest)
		So(err, ShouldBeNil)

		latestSnap, err := GetLatestAuthDBSnapshot(c)
		So(err, ShouldBeNil)
		So(latestSnap, ShouldResemble, latest)
	})
}
