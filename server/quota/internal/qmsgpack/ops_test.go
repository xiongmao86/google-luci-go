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

package qmsgpack

import (
	"strings"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	"github.com/vmihailenco/msgpack/v5"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/testing/assertions"
	"go.chromium.org/luci/server/quota/quotapb"
)

func TestCreateScriptArg(t *testing.T) {
	t.Parallel()

	Convey(`CreateScriptArg`, t, func() {
		appResources := map[string]stringset.Set{
			"app": stringset.NewFromSlice("qps"),
		}
		aid := func(appId, realm, resourceType, ns, name string) *quotapb.AccountID {
			return &quotapb.AccountID{
				AppId:        appId,
				Realm:        realm,
				ResourceType: resourceType,
				Namespace:    ns,
				Name:         name,
			}
		}
		pid := func(appId, realm, version, name string) *quotapb.PolicyID {
			return &quotapb.PolicyID{
				AppId:   appId,
				Realm:   realm,
				Version: version,
				Name:    name,
			}
		}

		Convey(`good`, func() {
			Convey(`empty`, func() {
				keys, encoded, err := CreateScriptArg(nil, "", nil)
				So(err, ShouldBeNil)
				So(keys, ShouldBeEmpty)
				val, err := msgpack.NewDecoder(strings.NewReader(encoded)).DecodeInterface()
				So(err, ShouldBeNil)
				So(val, ShouldResemble, []interface{}{
					int8(0),
					[]interface{}{},
					[]interface{}{},
				})
			})

			Convey(`sharedPolicy`, func() {
				keys, encoded, err := CreateScriptArg(appResources, "", []quotapb.Op{
					&quotapb.UpdateOp{
						Account:            aid("app", "proj:realm", "qps", "ns", "account"),
						Policy:             pid("app", "proj:@root", "ns", "policy"),
						Delta:              10,
						IgnorePolicyBounds: true,
					},
					&quotapb.ResetOp{
						Account: aid("app", "proj:realm", "qps", "ns", "account2"),
						Policy:  pid("app", "proj:@root", "ns", "policy"),
						Mode:    quotapb.ResetOp_DEFAULT,
					},
					&quotapb.SetOp{
						Account:            aid("app", "proj:realm", "qps", "ns", "account3"),
						Policy:             pid("app", "proj:@root", "ns", "policy"),
						Value:              321,
						IgnorePolicyBounds: true,
					},
				})
				So(err, ShouldBeNil)
				So(keys, ShouldResemble, []string{
					`"a~a~app~proj:realm~qps~ns~account`,
					`"a~p~app~proj:@root~ns`,
					`"a~a~app~proj:realm~qps~ns~account2`,
					`"a~a~app~proj:realm~qps~ns~account3`,
				})
				var val []interface{}
				So(msgpack.NewDecoder(strings.NewReader(encoded)).Decode(&val), ShouldBeNil)
				So(val, ShouldResemble, []interface{}{
					int8(0),
					[]interface{}{"policy"},
					[]interface{}{
						[]interface{}{int8(0), []interface{}{int8(1), []interface{}{int8(2), int8(1)}, int8(10), true}},
						[]interface{}{int8(1), []interface{}{int8(3), []interface{}{int8(2), int8(1)}, int8(0)}},
						[]interface{}{int8(2), []interface{}{int8(4), []interface{}{int8(2), int8(1)}, uint16(321), true}},
					},
				})
			})
		})

		Convey(`bad`, func() {
			Convey(`bad appId`, func() {
				_, _, err := CreateScriptArg(nil, "", []quotapb.Op{
					&quotapb.SetOp{
						Account: aid("notRegistered", "proj:realm", "qps", "ns", "account"),
					},
				})
				So(err, assertions.ShouldErrLike, "unknown appId")
			})
			Convey(`mismatched appId`, func() {
				appResources["app2"] = stringset.NewFromSlice("qps")
				_, _, err := CreateScriptArg(appResources, "reqid", []quotapb.Op{
					&quotapb.SetOp{
						Account: aid("app", "proj:realm", "qps", "ns", "account"),
						Policy:  pid("app2", "proj:@root", "ns", "policy"),
					},
				})
				So(err, assertions.ShouldErrLike, "must have matching")
			})
			Convey(`required policy`, func() {
				_, _, err := CreateScriptArg(appResources, "", []quotapb.Op{
					&quotapb.ResetOp{
						Account: aid("app", "proj:realm", "qps", "ns", "account"),
					},
				})
				So(err, assertions.ShouldErrLike, "policy is required")
			})
			Convey(`unknown resourceType`, func() {
				_, _, err := CreateScriptArg(appResources, "", []quotapb.Op{
					&quotapb.UpdateOp{
						Account: aid("app", "proj:realm", "badResource", "ns", "account"),
						Policy:  pid("app", "proj:@root", "ns", "policy"),
					},
				})
				So(err, assertions.ShouldErrLike, "unknown resource_type")
			})
		})
	})
}
