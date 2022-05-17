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

package process

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	. "github.com/smartystreets/goconvey/convey"
)

func TestProtoPathConstruction(t *testing.T) {
	t.Parallel()

	Convey(`ProtoPath`, t, func() {
		Convey(`can be constructed from fields`, func() {
			desc := (&Outer{}).ProtoReflect().Descriptor()
			fieldA := desc.Fields().ByName("single_inner")
			fieldB := fieldA.Message().Fields().ByName("regular")

			pth := ProtoPath{
				ProtoPathField{fieldA},
				ProtoPathField{fieldB},
			}

			So(pth.String(), ShouldResemble, ".single_inner.regular")

			msg := &Outer{SingleInner: &Inner{Regular: "sup"}}
			So(pth.Retrieve(msg), ShouldResemble, protoreflect.ValueOf("sup"))
		})

		Convey(`supports string map fields`, func() {
			desc := (&Outer{}).ProtoReflect().Descriptor()
			fieldA := desc.Fields().ByName("map_inner")
			fieldB := fieldA.MapValue().Message().Fields().ByName("regular")

			pth := ProtoPath{
				ProtoPathField{fieldA},
				ProtoPathMapKey(protoreflect.MapKey(protoreflect.ValueOf("neat"))),
				ProtoPathField{fieldB},
			}

			So(pth.String(), ShouldResemble, ".map_inner[\"neat\"].regular")

			msg := &Outer{MapInner: map[string]*Inner{
				"neat": {Regular: "sup"}},
			}
			So(pth.Retrieve(msg), ShouldResemble, protoreflect.ValueOf("sup"))
		})

		Convey(`supports integer map fields`, func() {
			desc := (&Outer{}).ProtoReflect().Descriptor()
			fieldA := desc.Fields().ByName("int_map_inner")
			fieldB := fieldA.MapValue().Message().Fields().ByName("regular")

			pth := ProtoPath{
				ProtoPathField{fieldA},
				ProtoPathMapKey(protoreflect.ValueOfInt32(100).MapKey()),
				ProtoPathField{fieldB},
			}

			So(pth.String(), ShouldResemble, ".int_map_inner[100].regular")

			msg := &Outer{IntMapInner: map[int32]*Inner{
				100: {Regular: "sup"}},
			}
			So(pth.Retrieve(msg), ShouldResemble, protoreflect.ValueOf("sup"))
		})

		Convey(`supports repeated fields`, func() {
			desc := (&Outer{}).ProtoReflect().Descriptor()
			fieldA := desc.Fields().ByName("multi_inner")
			fieldB := fieldA.Message().Fields().ByName("regular")

			pth := ProtoPath{
				ProtoPathField{fieldA},
				ProtoPathListIdx(2),
				ProtoPathField{fieldB},
			}

			So(pth.String(), ShouldResemble, ".multi_inner[2].regular")

			msg := &Outer{MultiInner: []*Inner{
				{Regular: "nope"},
				{Regular: "nope"},
				{Regular: "sup"},
			}}
			So(pth.Retrieve(msg), ShouldResemble, protoreflect.ValueOf("sup"))
		})
	})
}
