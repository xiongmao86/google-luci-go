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
	Convey("Requesting snapshot for id: 1829", t, func() {
		c := memory.Use(context.Background())
		snap := &AuthDBSnapshot{
			ID:             1830,
			AuthDBDeflated: []byte{1, 2, 3, 4},
			AuthDBSha256:   "55b7256d50792fe8ee48d1237902f5b10e8ac4a82515ee87793f9562688516e3",
			CreatedTS:      time.Date(2015, time.October, 23, 19, 2, 0, 0, time.UTC),
		}

		_, err := GetAuthDBSnapshot(c, snap.ID)
		So(err, ShouldEqual, datastore.ErrNoSuchEntity)

		err = datastore.Put(c, snap)
		So(err, ShouldBeNil)

		// Test if GetAuthDBSnapshot can retrieve Snapshot
		snapshot, err := GetAuthDBSnapshot(c, snap.ID)
		So(err, ShouldBeNil)
		So(snapshot, ShouldResemble, &AuthDBSnapshot{
			ID:             1830,
			AuthDBDeflated: []byte{1, 2, 3, 4},
			AuthDBSha256:   "55b7256d50792fe8ee48d1237902f5b10e8ac4a82515ee87793f9562688516e3",
			CreatedTS:      time.Date(2015, time.October, 23, 19, 2, 0, 0, time.UTC),
		})
	})
}
