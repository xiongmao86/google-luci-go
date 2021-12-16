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
	"context"
	"flag"
	"fmt"
	"io/ioutil"
	"net/http"
	"os"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	"go.chromium.org/luci/auth"
	bbpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/grpc/prpc"

	"go.chromium.org/luci/cv/api/recipe/v1"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestParseOutput(t *testing.T) {
	ctx := context.Background()
	Convey("parseOutput", t, func() {
		Convey("Allow reuse", func() {
			Convey("For full runs", func() {
				result := ParseBuildResult(ctx, loadTestBuild("reuse_full"))
				So(result.parsedOutput, ShouldResembleProto, &recipe.Output{
					Reuse: []*recipe.Output_Reuse{{ModeRegexp: "FULL_RUN"}},
				})
				So(result.isTransFailure, ShouldBeFalse)
				So(result.valueErrors, ShouldHaveLength, 0)
			})
			Convey("For dry runs", func() {
				result := ParseBuildResult(ctx, loadTestBuild("reuse_dry"))
				So(result.parsedOutput, ShouldResembleProto, &recipe.Output{
					Reuse: []*recipe.Output_Reuse{{ModeRegexp: "DRY_RUN"}},
				})
				So(result.isTransFailure, ShouldBeFalse)
				So(result.valueErrors, ShouldHaveLength, 0)
			})
		})
		Convey("Triggered ids", func() {
			Convey("Legacy property only", func() {
				result := ParseBuildResult(ctx, loadTestBuild("triggered_builds_legacy"))
				So(result.parsedOutput, ShouldResembleProto, &recipe.Output{
					TriggeredBuildIds: []int64{8832715138311111281},
				})
				So(result.isTransFailure, ShouldBeFalse)
				So(result.valueErrors, ShouldHaveLength, 0)
			})
			Convey("Proto property only", func() {
				result := ParseBuildResult(ctx, loadTestBuild("triggered_builds_new"))
				So(result.parsedOutput, ShouldResembleProto, &recipe.Output{
					TriggeredBuildIds: []int64{8832715138311111281},
				})
				So(result.isTransFailure, ShouldBeFalse)
			})
			Convey("Proto overrides legacy", func() {
				// In this test, legacy has a different triggered build id, the
				// id set in the protobuf property should be the one in the
				// returned output.
				result := ParseBuildResult(ctx, loadTestBuild("triggered_builds_conflict"))
				So(result.parsedOutput, ShouldResembleProto, &recipe.Output{
					TriggeredBuildIds: []int64{8832715138311111281},
				})
				So(result.isTransFailure, ShouldBeFalse)
				So(result.valueErrors, ShouldHaveLength, 0)
			})
		})
		Convey("Do not retry", func() {
			Convey("Legacy property only", func() {
				result := ParseBuildResult(ctx, loadTestBuild("retry_denied_legacy"))
				So(result.parsedOutput, ShouldResembleProto, &recipe.Output{Retry: recipe.Output_OUTPUT_RETRY_DENIED})
				So(result.isTransFailure, ShouldBeFalse)
				So(result.valueErrors, ShouldHaveLength, 0)
			})
			Convey("Proto property only", func() {
				result := ParseBuildResult(ctx, loadTestBuild("retry_denied_new"))
				So(result.parsedOutput, ShouldResembleProto, &recipe.Output{Retry: recipe.Output_OUTPUT_RETRY_DENIED})
				So(result.isTransFailure, ShouldBeFalse)
				So(result.valueErrors, ShouldHaveLength, 0)
			})
			Convey("Proto overrides legacy", func() {
				// In this test, the protobuf-based property allows retry and
				// the legacy property denies it.
				// Test that the protobuf property overrides the legacy one.
				result := ParseBuildResult(ctx, loadTestBuild("retry_denied_conflict"))
				So(result.parsedOutput, ShouldResembleProto, &recipe.Output{Retry: recipe.Output_OUTPUT_RETRY_ALLOWED})
				So(result.isTransFailure, ShouldBeFalse)
				So(result.valueErrors, ShouldHaveLength, 0)
			})
		})
		Convey("Transient failure", func() {
			result := ParseBuildResult(ctx, loadTestBuild("transient_failure"))
			So(result.parsedOutput, ShouldResembleProto, &recipe.Output{})
			So(result.isTransFailure, ShouldBeTrue)
			So(result.valueErrors, ShouldHaveLength, 0)
		})
		Convey("No properties", func() {
			result := ParseBuildResult(ctx, loadTestBuild("no_props"))
			So(result.parsedOutput, ShouldBeNil)
			So(result.isTransFailure, ShouldBeFalse)
			So(result.valueErrors, ShouldHaveLength, 0)
		})
		Convey("Bad data", func() {
			result := ParseBuildResult(ctx, loadTestBuild("bad_data"))
			So(result.parsedOutput, ShouldResembleProto, &recipe.Output{})
			So(result.isTransFailure, ShouldBeFalse)
			So(result.valueErrors, ShouldHaveLength, 3)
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

var downloadBuildFlag = flag.Int64("download-build", 0, "Fetches & stores test data for a given build ID.\n\nFor internal builds, run inside luci-auth context, but beware of confidental data.")

func TestDownloadBuild(t *testing.T) {
	Convey("Downloading works if configured", t, func() {
		if *downloadBuildFlag > 0 {
			So(downloadFixture(context.Background(), *downloadBuildFlag), ShouldBeNil)
		}
	})
}

func downloadFixture(ctx context.Context, buildID int64) error {
	opts := auth.Options{}
	opts.PopulateDefaults()
	rt, err := auth.NewAuthenticator(ctx, auth.OptionalLogin, opts).Transport()
	if err != nil {
		return err
	}
	client := bbpb.NewBuildsPRPCClient(&prpc.Client{
		C:    &http.Client{Transport: rt},
		Host: "cr-buildbucket.appspot.com",
	})
	build, err := client.GetBuild(ctx, &bbpb.GetBuildRequest{Id: buildID, Mask: tryjobBuildMask})
	if err != nil {
		return err
	}

	buildJSON, err := protojson.MarshalOptions{Indent: "    "}.Marshal(build)
	if err != nil {
		return err
	}

	fName := fmt.Sprintf("testdata/%d.json", buildID)
	if err := os.WriteFile(fName, buildJSON, 0644); err != nil {
		return err
	}

	fmt.Printf("Downloaded build %d to %q\n", buildID, fName)
	return nil
}
