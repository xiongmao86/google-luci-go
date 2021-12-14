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

package buildbucket

import (
	"fmt"
	"io/ioutil"
	"testing"

	bbpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/cv/api/recipe/v1"
	"google.golang.org/protobuf/encoding/protojson"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestParseOutput(t *testing.T) {
	Convey("parseOutput", t, func() {
		Convey("Full run reuse", func() {
			out, transient, err := parseProperties(loadTestBuild("8831742013603886929"))
			So(out, ShouldResembleProto, &recipe.Output{
				Reuse: []*recipe.Output_Reuse{{ModeRegexp: "FULL_RUN"}},
			})
			So(transient, ShouldBeFalse)
			So(err, ShouldBeNil)
		})
		Convey("Dry run reuse", func() {
			out, transient, err := parseProperties(loadTestBuild("8831019329452572449"))
			So(out, ShouldResembleProto, &recipe.Output{
				Reuse: []*recipe.Output_Reuse{{ModeRegexp: "DRY_RUN"}},
			})
			So(transient, ShouldBeFalse)
			So(err, ShouldBeNil)
		})
		Convey("Triggered ids", func() {
			out, transient, err := parseProperties(loadTestBuild("8832715245755909585"))
			So(out, ShouldResembleProto, &recipe.Output{
				TriggeredBuildIds: []int64{8832715138311111281},
			})
			So(transient, ShouldBeFalse)
			So(err, ShouldBeNil)
		})
		Convey("Do not retry", func() {
			out, transient, err := parseProperties(loadTestBuild("8827882239020532625"))
			So(out, ShouldResembleProto, &recipe.Output{Retry: recipe.Output_OUTPUT_RETRY_DENIED})
			So(transient, ShouldBeFalse)
			So(err, ShouldBeNil)
		})
	})
}

func loadTestBuild(fixtureBaseName string) *bbpb.Build {
	data, err := ioutil.ReadFile(fmt.Sprintf("testdata/%s.json", fixtureBaseName))
	if err != nil {
		panic(err)
	}
	ret := &bbpb.Build{}
	if err := protojson.Unmarshal(data, ret); err != nil {
		panic(err)
	}
	return ret
}
