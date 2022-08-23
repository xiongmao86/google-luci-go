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
	"io"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
	"go.chromium.org/luci/server/quota/quotapb"
)

func TestPolicy(t *testing.T) {
	t.Parallel()

	Convey(`Policy`, t, func() {
		p := &Policy{
			Default: 50,
			Limit:   1234567890,
			Refill: PolicyRefill{
				Units:     10000,
				EverySecs: 1,
			},
			LifetimeSecs: 20,
		}

		Convey(`with refill`, func() {
			Convey(`toProto`, func() {
				pb := p.ToProto()
				So(pb, ShouldResembleProto, &quotapb.Policy{
					Default: 50,
					Limit:   1234567890,
					Refill: &quotapb.Policy_Refill{
						Units:     10000,
						EverySecs: 1,
					},
					LifetimeSecs: 20,
				})

				Convey(`fromProto`, func() {
					So((&Policy{}).FromProto(pb), ShouldResemble, p)
				})
			})

			Convey(`to msgpack`, func() {
				mpk := p.ToMsgpack()
				So(string(mpk), ShouldResemble,
					"\x00\x942\xceI\x96\x02Ғ\xcd'\x10\x01\x14")

				Convey(`from msgpack`, func() {
					newA, err := (&Policy{}).FromMpack(mpk)
					So(err, ShouldBeNil)
					So(newA, ShouldResemble, p)
				})

				Convey(`corruption`, func() {
					mpk = mpk[:9]
					_, err := (&Policy{}).FromMpack(mpk)
					So(err, ShouldErrLike, io.EOF)
				})

				Convey(`unknown version number`, func() {
					mpk[0] = 1 // msgpack encoding for `1`
					_, err := (&Policy{}).FromMpack(mpk)
					So(err, ShouldErrLike, "unrecognized Policy version: 1")
				})
			})

		})

		Convey(`without refill`, func() {
			p.Refill = PolicyRefill{}

			Convey(`toProto`, func() {
				pb := p.ToProto()
				So(pb, ShouldResembleProto, &quotapb.Policy{
					Default:      50,
					Limit:        1234567890,
					LifetimeSecs: 20,
				})

				Convey(`fromProto`, func() {
					So((&Policy{}).FromProto(pb), ShouldResemble, p)
				})
			})

			Convey(`to msgpack`, func() {
				mpk := p.ToMsgpack()
				So(string(mpk), ShouldResemble,
					"\x00\x942\xceI\x96\x02Ғ\x00\x00\x14")

				Convey(`from msgpack`, func() {
					newA, err := (&Policy{}).FromMpack(mpk)
					So(err, ShouldBeNil)
					So(newA, ShouldResemble, p)
				})
			})

		})
	})
}
