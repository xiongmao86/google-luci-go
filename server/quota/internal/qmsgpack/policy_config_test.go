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
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
	"go.chromium.org/luci/server/quota/quotapb"
)

func TestPolicyConfig(t *testing.T) {
	t.Parallel()

	Convey(`PolicyConfig`, t, func() {
		p := &PolicyConfig{
			Namespace:   "app|proj/someProject",
			PolicyNames: []string{"a", "b", "c"},
			Policies: []*Policy{
				{Default: 50, Limit: 6000},
				{Default: 50, Limit: 6000, Refill: &PolicyRefill{Units: 20, EverySecs: 1}},
				{Default: 50, Limit: 6000, Refill: &PolicyRefill{Units: 2000, EverySecs: 5}},
			},
		}

		Convey(`toProto`, func() {
			pb := p.ToProto()
			So(pb, ShouldResembleProto, &quotapb.PolicyConfig{
				Namespace: "app|proj/someProject",
				Policies: map[string]*quotapb.Policy{
					"a": {Default: 50, Limit: 6000},
					"b": {Default: 50, Limit: 6000, Refill: &quotapb.Policy_Refill{Units: 20, EverySecs: 1}},
					"c": {Default: 50, Limit: 6000, Refill: &quotapb.Policy_Refill{Units: 2000, EverySecs: 5}},
				},
			})

			Convey(`fromProto`, func() {
				So((&PolicyConfig{}).FromProto(pb), ShouldResemble, p)
			})
		})

		Convey(`to msgpack`, func() {
			mpk := p.ToMsgpack()
			So(string(mpk), ShouldResemble,
				"\x00\x93\xb4app|proj/someProject\x93\xa1a\xa1b\xa1c\x93\x932\xcd\x17p\xc0\x932\xcd\x17p\x92\x14\x01\x932\xcd\x17p\x92\xcd\a\xd0\x05")

			Convey(`from msgpack`, func() {
				newA, err := (&PolicyConfig{}).FromMpack(mpk)
				So(err, ShouldBeNil)
				So(newA, ShouldResemble, p)
			})

			Convey(`corruption`, func() {
				mpk = mpk[:9]
				_, err := (&PolicyConfig{}).FromMpack(mpk)
				So(err, ShouldErrLike, "truncated msgpack data")
			})

			Convey(`unknown version number`, func() {
				mpk[0] = 1 // msgpack encoding for `1`
				_, err := (&PolicyConfig{}).FromMpack(mpk)
				So(err, ShouldErrLike, "unrecognized PolicyConfig version: 1")
			})
		})
	})
}
