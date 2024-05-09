// Copyright 2024 The LUCI Authors.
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

package protoutil

import (
	"testing"

	"github.com/google/cel-go/cel"
	"google.golang.org/protobuf/types/known/structpb"

	pb "go.chromium.org/luci/buildbucket/proto"

	. "github.com/smartystreets/goconvey/convey"
)

func TestBuildCel(t *testing.T) {
	t.Parallel()

	Convey("BuildCelEnv", t, func() {
		env, err := NewBuildCelEnv()
		So(err, ShouldBeNil)
		Convey("failed unrecognized build field", func() {
			_, err = env.Compile(`has(build.random)`, cel.BoolType)
			So(err, ShouldNotBeNil)
			_, err := env.Compile(`build.random`, cel.StringType)
			So(err, ShouldNotBeNil)
		})

		Convey("failed unmatched type", func() {
			_, err := env.Compile(`build.tags`, cel.StringType)
			So(err, ShouldNotBeNil)
		})

		Convey("pass", func() {
			Convey("bool", func() {
				_, err = env.Compile(`has(build.tags)`, cel.BoolType)
				So(err, ShouldBeNil)
			})

			Convey("string", func() {
				Convey("build expression", func() {
					ast, err := env.Compile(`build.summary_markdown`, cel.StringType)
					So(err, ShouldBeNil)
					prg, err := env.Program(ast)
					So(err, ShouldBeNil)
					b := &pb.Build{
						SummaryMarkdown: "summary",
					}
					out, _, err := prg.Eval(map[string]any{"build": b})
					So(err, ShouldBeNil)
					So(out.Value().(string), ShouldEqual, "summary")
				})

				Convey("string literal", func() {
					ast, err := env.Compile(`"build.random"`, cel.StringType)
					So(err, ShouldBeNil)
					prg, err := env.Program(ast)
					So(err, ShouldBeNil)
					b := &pb.Build{}
					out, _, err := prg.Eval(map[string]any{"build": b})
					So(err, ShouldBeNil)
					So(out.Value().(string), ShouldEqual, "build.random")
				})
			})
		})
	})

	Convey("BoolBuildCel", t, func() {
		Convey("fail", func() {
			_, err := NewBoolBuildCel([]string{`has(build.tags)`, `has(build.random)`})
			So(err, ShouldNotBeNil)
		})

		Convey("work", func() {
			bbc, err := NewBoolBuildCel([]string{`has(build.tags)`, `has(build.input.properties.pro_key)`})
			So(err, ShouldBeNil)

			Convey("not match", func() {
				pass, err := bbc.Eval(&pb.Build{})
				So(err, ShouldBeNil)
				So(pass, ShouldBeFalse)
			})

			Convey("partial match", func() {
				b := &pb.Build{
					Input: &pb.Build_Input{
						Properties: &structpb.Struct{
							Fields: map[string]*structpb.Value{
								"key": {
									Kind: &structpb.Value_StringValue{
										StringValue: "value",
									},
								},
							},
						},
					},
					Tags: []*pb.StringPair{
						{
							Key:   "os",
							Value: "mac",
						},
					},
				}
				pass, err := bbc.Eval(b)
				So(err, ShouldBeNil)
				So(pass, ShouldBeFalse)
			})

			Convey("pass", func() {
				b := &pb.Build{
					Input: &pb.Build_Input{
						Properties: &structpb.Struct{
							Fields: map[string]*structpb.Value{
								"pro_key": {
									Kind: &structpb.Value_StringValue{
										StringValue: "value",
									},
								},
							},
						},
					},
					Tags: []*pb.StringPair{
						{
							Key:   "os",
							Value: "mac",
						},
					},
				}
				pass, err := bbc.Eval(b)
				So(err, ShouldBeNil)
				So(pass, ShouldBeTrue)
			})

		})

	})

	Convey("StringMapBuildCel", t, func() {
		Convey("fail", func() {
			Convey("string unrecognized", func() {
				_, err := NewStringMapBuildCel(map[string]string{
					"b": `random_string_literal`,
				})
				So(err, ShouldNotBeNil)
			})
			Convey("type unmatched", func() {
				_, err := NewStringMapBuildCel(map[string]string{
					"b": `build.tags`,
				})
				So(err, ShouldNotBeNil)
			})
		})
		Convey("work", func() {
			smbc, err := NewStringMapBuildCel(map[string]string{
				"a": `build.summary_markdown`,
				"b": `"random_string_literal"`,
				"c": `build.cancellation_markdown`,
				"d": `build.tags.get_value("os")`,
			})
			So(err, ShouldBeNil)
			b := &pb.Build{
				SummaryMarkdown:      "summary",
				CancellationMarkdown: "cancel",
				Tags: []*pb.StringPair{
					{
						Key:   "os",
						Value: "mac",
					},
				},
			}
			expected := map[string]string{
				"a": "summary",
				"b": "random_string_literal",
				"c": "cancel",
				"d": "mac",
			}
			out, err := smbc.Eval(b)
			So(err, ShouldBeNil)
			So(out, ShouldResemble, expected)

			out, err = smbc.Eval(&pb.Build{})
			expected = map[string]string{
				"a": "",
				"b": "random_string_literal",
				"c": "",
				"d": "",
			}
			So(err, ShouldBeNil)
			So(out, ShouldResemble, expected)
		})
	})

	Convey("tags", t, func() {
		Convey("has_key", func() {
			bbc, err := NewBoolBuildCel([]string{`build.tags.has_key("os")`, `build.tags.exists(t, t.key=="os")`})
			So(err, ShouldBeNil)
			Convey("not matched", func() {
				b := &pb.Build{
					Tags: []*pb.StringPair{
						{
							Key:   "key",
							Value: "value",
						},
					},
				}
				pass, err := bbc.Eval(b)
				So(err, ShouldBeNil)
				So(pass, ShouldBeFalse)
			})
			Convey("matched", func() {
				b := &pb.Build{
					Tags: []*pb.StringPair{
						{
							Key:   "os",
							Value: "Mac",
						},
					},
				}
				pass, err := bbc.Eval(b)
				So(err, ShouldBeNil)
				So(pass, ShouldBeTrue)
			})
		})
		Convey("get_value", func() {
			bbc, err := NewStringMapBuildCel(map[string]string{"os": `build.tags.get_value("os")`})
			So(err, ShouldBeNil)
			Convey("not found", func() {
				b := &pb.Build{
					Tags: []*pb.StringPair{
						{
							Key:   "key",
							Value: "value",
						},
					},
				}
				res, err := bbc.Eval(b)
				So(err, ShouldBeNil)
				So(res, ShouldResemble, map[string]string{"os": ""})
			})
			Convey("found", func() {
				b := &pb.Build{
					Tags: []*pb.StringPair{
						{
							Key:   "os",
							Value: "Mac",
						},
					},
				}
				res, err := bbc.Eval(b)
				So(err, ShouldBeNil)
				So(res, ShouldResemble, map[string]string{"os": "Mac"})
			})
		})
	})
}
