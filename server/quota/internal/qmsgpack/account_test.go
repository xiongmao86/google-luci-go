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
	"go.chromium.org/luci/common/clock/testclock"
	. "go.chromium.org/luci/common/testing/assertions"
	"go.chromium.org/luci/server/quota/quotapb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestAccount(t *testing.T) {
	t.Parallel()
	nowSecs := testclock.TestRecentTimeUTC.Second()

	Convey(`Account`, t, func() {
		a := &Account{
			Resources:   123456789,
			LastUpdated: uint64(nowSecs),
			LastRefill:  uint64(nowSecs),
			PolicyKey:   `"a~p~app|proj/someProject~$0|deadbeefblahblah`,
			PolicyName:  `place|fleems/sec|*@example.com`,
		}

		Convey(`with lastpolicy`, func() {
			Convey(`toProto`, func() {
				pb, err := a.ToProto()
				So(err, ShouldBeNil)
				polref := &quotapb.PolicyID{
					Namespace: "app|proj/someProject",
					Version:   "$0|deadbeefblahblah",
					Name:      `place|fleems/sec|*@example.com`,
				}
				So(pb, ShouldResembleProto, &quotapb.Account{
					Resources:   123456789,
					LastUpdated: &timestamppb.Timestamp{Seconds: int64(nowSecs)},
					LastRefill:  &timestamppb.Timestamp{Seconds: int64(nowSecs)},
					LastPolicy:  polref,
				})

				Convey(`fromProto`, func() {
					So((&Account{}).FromProto(pb), ShouldResemble, a)
				})
			})

			Convey(`to msgpack`, func() {
				mpk := a.ToMsgpack()
				So(string(mpk), ShouldResemble,
					"\x00\x95\xce\a[\xcd\x15\x06\x06\xd9-\"a~p~app|proj/someProject~$0|deadbeefblahblah\xbeplace|fleems/sec|*@example.com")

				Convey(`from msgpack`, func() {
					newA, err := (&Account{}).FromMpack(mpk)
					So(err, ShouldBeNil)
					So(newA, ShouldResemble, a)
				})

				Convey(`corruption`, func() {
					mpk = mpk[:9]
					_, err := (&Account{}).FromMpack(mpk)
					So(err, ShouldErrLike, "truncated msgpack data")
				})

				Convey(`unknown version number`, func() {
					mpk[0] = 1 // msgpack encoding for `1`
					_, err := (&Account{}).FromMpack(mpk)
					So(err, ShouldErrLike, "unrecognized Account version: 1")
				})
			})

		})

		Convey(`without lastpolicy`, func() {
			a.PolicyKey = ""
			a.PolicyName = ""

			Convey(`toProto`, func() {
				pb, err := a.ToProto()
				So(err, ShouldBeNil)
				So(pb, ShouldResembleProto, &quotapb.Account{
					Resources:   123456789,
					LastUpdated: &timestamppb.Timestamp{Seconds: int64(nowSecs)},
					LastRefill:  &timestamppb.Timestamp{Seconds: int64(nowSecs)},
				})

				Convey(`fromProto`, func() {
					So((&Account{}).FromProto(pb), ShouldResemble, a)
				})
			})

			Convey(`to msgpack`, func() {
				mpk := a.ToMsgpack()
				So(string(mpk), ShouldResemble,
					"\x00\x95\xce\a[\xcd\x15\x06\x06\xa0\xa0")

				Convey(`from msgpack`, func() {
					newA, err := (&Account{}).FromMpack(mpk)
					So(err, ShouldBeNil)
					So(newA, ShouldResemble, a)
				})
			})

		})
	})
}
