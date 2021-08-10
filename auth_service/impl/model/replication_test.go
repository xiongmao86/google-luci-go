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
	"time"

	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"

	. "github.com/smartystreets/goconvey/convey"
)

func TestGetAuthDBSnapshot(t *testing.T) {
	t.Parallel()
	Convey("Testing GetAuthDBSnapshot", t, func() {
		c := memory.Use(context.Background())
		expectedSnapshot := &AuthDBSnapshot{
			ID:             1830,
			AuthDBDeflated: []byte{1, 2, 3, 4},
			AuthDBSha256:   "ADUMMYSHA256",
			CreatedTS:      time.Date(2015, time.October, 23, 19, 2, 0, 0, time.UTC),
		}

		_, err := GetAuthDBSnapshot(c, expectedSnapshot.ID)
		So(err, ShouldEqual, datastore.ErrNoSuchEntity)

		err = datastore.Put(c, expectedSnapshot)
		So(err, ShouldBeNil)

		// Test if GetAuthDBSnapshot can retrieve Snapshot
		actualSnapshot, err := GetAuthDBSnapshot(c, expectedSnapshot.ID)
		So(err, ShouldBeNil)
		So(actualSnapshot, ShouldResemble, expectedSnapshot)
	})
}

func TestGetAuthDBSnapshotLatest(t *testing.T) {
	t.Parallel()
	Convey("Retrieving AuthDBSnapshotLatest", t, func() {
		c := memory.Use(context.Background())
		oldLatest := &AuthDBSnapshotLatest{
			AuthDBRev:    1,
			AuthDBSha256: "ADUMMYSHA256",
			ModifiedTS:   time.Date(2021, time.August, 10, 10, 24, 0, 0, time.UTC),
		}

		newLatest := &AuthDBSnapshotLatest{
			AuthDBRev:    2,
			AuthDBSha256: "ADUMMYSHA256",
			ModifiedTS:   time.Date(2021, time.August, 11, 10, 24, 0, 0, time.UTC),
		}

		// Dealing with oldLatest entity
		err := datastore.Get(c, oldLatest)
		So(err, ShouldEqual, datastore.ErrNoSuchEntity)

		err = datastore.Put(c, oldLatest)
		So(err, ShouldBeNil)

		actualLatestSnap, err := GetLatestAuthDBSnapshot(c)
		So(err, ShouldBeNil)
		So(actualLatestSnap, ShouldResemble, oldLatest)

		// Dealing with newLatest entity
		err = datastore.Put(c, newLatest)
		So(err, ShouldBeNil)

		actualLatestSnap, err = GetLatestAuthDBSnapshot(c)
		So(err, ShouldBeNil)
		So(actualLatestSnap, ShouldResemble, newLatest)
	})
}
