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

package quotakeys

import (
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
	"go.chromium.org/luci/server/quota/quotapb"
)

func TestPolicyConfigKey(t *testing.T) {
	t.Parallel()

	Convey(`PolicyConfigKey`, t, func() {
		Convey(`content addressed`, func() {
			id := &quotapb.PolicyConfigID{
				AppId:       "app",
				Realm:       "proj:@project",
				VersionKind: quotapb.PolicyConfigID_HASH_V1,
				Version:     "deadbeef",
			}
			key := PolicyConfigKey(id)
			So(key, ShouldResemble, `"a~p~app~proj:@project~$1:deadbeef`)

			newID, err := ParsePolicyConfigKey(key)
			So(err, ShouldBeNil)
			So(newID, ShouldResembleProto, id)
		})

		Convey(`manually versioned`, func() {
			id := &quotapb.PolicyConfigID{
				AppId:       "app",
				Realm:       "proj:@project",
				VersionKind: quotapb.PolicyConfigID_MANUAL,
				Version:     "deadbeef",
			}
			key := PolicyConfigKey(id)
			So(key, ShouldResemble, `"a~p~app~proj:@project~#deadbeef`)

			newID, err := ParsePolicyConfigKey(key)
			So(err, ShouldBeNil)
			So(newID, ShouldResembleProto, id)
		})
	})
}
