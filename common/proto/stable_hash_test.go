// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package proto

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"go.chromium.org/luci/common/proto/internal/testingpb"

	. "github.com/smartystreets/goconvey/convey"
	"google.golang.org/protobuf/types/known/anypb"
)

func TestProtoHash(t *testing.T) {
	Convey("stable hash for proto message", t, func() {
		h := sha256.New()
		Convey("full proto", func() {
			err := StableHash(h, &testingpb.Full{})
			So(err, ShouldBeNil)
			So(fmt.Sprintf("%x", h.Sum(nil)), ShouldEqual, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")
		})
		Convey("any proto", func() {
			msg, err := anypb.New(&testingpb.Simple{})
			So(err, ShouldBeNil)
			err = StableHash(h, msg)
			So(err, ShouldBeNil)
		})
		Convey("any proto without type", func() {
			err := StableHash(h, &anypb.Any{})
			So(err, ShouldNotBeNil)
			So(err.Error(), ShouldContainSubstring, "invalid empty type URL")
		})
		Convey("unknown field", func() {
			drv := &testingpb.Simple{}
			drv.ProtoReflect().SetUnknown([]byte{0})
			err := StableHash(h, drv)
			So(err, ShouldNotBeNil)
			So(err.Error(), ShouldContainSubstring, "unknown fields cannot be hashed")
		})
	})
}
