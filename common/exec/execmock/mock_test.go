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

package execmock

import (
	"testing"
	//. "github.com/smartystreets/goconvey/convey"
	//. "go.chromium.org/luci/common/testing/assertions"
)

func TestEntry(t *testing.T) {
	t.Parallel()

	//	Convey(`Entry`, t, func() {
	//		ctx := context.Background()
	//
	//		Convey(`Args`, func() {
	//			Convey(`valid`, func() {
	//				e := NewEntry(SimpleRunner{}).WithArgs("hello", "/(there|you)/")
	//				So(e.matches(MockCriteria{Args: []string{"hello", "there"}}), ShouldBeTrue)
	//				So(e.matches(MockCriteria{Args: []string{"hello", "you"}}), ShouldBeTrue)
	//				So(e.matches(MockCriteria{Args: []string{"hello", "sir"}}), ShouldBeFalse)
	//			})
	//
	//			Convey(`invalid`, func() {
	//				So(func() {
	//					NewEntry(SimpleRunner{}).WithArgs("/*/")
	//				}, ShouldPanicLike, "invalid regexp")
	//			})
	//		})
	//
	//		Convey(`Env`, func() {
	//			Convey(`valid`, func() {
	//				Convey(`single`, func() {
	//					e := NewEntry(SimpleRunner{}).WithEnv("SOMETHING", "/cool.beans/")
	//					So(e.matches(MockCriteria{Env: []string{"SOMETHING=cool beans"}}), ShouldBeTrue)
	//					So(e.matches(MockCriteria{Env: []string{"SOMETHING=cool?beans"}}), ShouldBeTrue)
	//					So(e.matches(MockCriteria{Env: []string{"SOMETHING=cool pintos"}}), ShouldBeFalse)
	//
	//					Convey(`double`, func() {
	//						e = e.WithEnv("OTHER", "nerds")
	//						So(e.matches(MockCriteria{Env: []string{"SOMETHING=cool beans"}}), ShouldBeFalse)
	//						So(e.matches(MockCriteria{Env: []string{"SOMETHING=cool beans", "OTHER=nerds"}}), ShouldBeTrue)
	//					})
	//
	//					Convey(`negative`, func() {
	//						e = e.WithEnv("OTHER", "!")
	//						So(e.matches(MockCriteria{Env: []string{"SOMETHING=cool beans"}}), ShouldBeTrue)
	//						So(e.matches(MockCriteria{Env: []string{"SOMETHING=cool beans", "OTHER=nerds"}}), ShouldBeFalse)
	//					})
	//				})
	//			})
	//
	//			Convey(`invalid`, func() {
	//				So(func() {
	//					NewEntry(SimpleRunner{}).WithEnv("SOMETHING", "/*/")
	//				}, ShouldPanicLike, "invalid regexp")
	//			})
	//		})
	//
	//		Convey(`Limit`, func() {
	//			hundo := 100
	//			e := NewErrEntry(errors.New("what")).WithLimit(100)
	//			So(e, ShouldResemble, Entry{
	//				StartError: errors.New("what"),
	//				Limit:      &hundo,
	//			})
	//			So(e.WithLimit(0), ShouldResemble, Entry{
	//				StartError: errors.New("what"),
	//			})
	//		})
	//
	//		Convey(`Add`, func() {
	//			Convey(`valid`, func() {
	//				ctx, closer := Init(ctx)
	//				defer closer()
	//
	//				e := NewEntry(SimpleRunner{})
	//				e.Add(ctx)
	//				So(GetState(ctx).GetEntry(MockCriteria{}), ShouldResemble, &e)
	//			})
	//			Convey(`invalid`, func() {
	//				Convey(`bad ctx`, func() {
	//					So(func() {
	//						NewErrEntry(errors.New("what")).Add(ctx)
	//					}, ShouldPanicLike, "call Init() first")
	//				})
	//				Convey(`bad Entry`, func() {
	//					So(func() {
	//						Entry{}.Add(ctx)
	//					}, ShouldPanicLike, "cannot have an execmock.Entry with neither")
	//					So(func() {
	//						Entry{
	//							Runner:     SimpleRunner{},
	//							StartError: errors.New("what"),
	//						}.Add(ctx)
	//					}, ShouldPanicLike, "cannot have an execmock.Entry with both")
	//				})
	//			})
	//		})
	//	})

}

/*
func TestMockState(t *testing.T) {
	t.Parallel()

	Convey(`MockState`, t, func() {
		ctx := context.Background()

		Convey(`get without Init`, func() {
			So(GetState(ctx), ShouldBeNil)
		})

		Convey(`ResetState without Init`, func() {
			So(func() { ResetState(ctx) }, ShouldPanicLike, "call Init() first")
		})

		ctx, closer := Init(ctx)
		defer closer()

		Convey(`double init fails`, func() {
			So(func() { Init(ctx) }, ShouldPanicLike, "double mock state")
		})

		Convey(`GetEntry`, func() {
			Convey(`hit (simple)`, func() {
				e := NewEntry(SimpleRunner{ExitCode: 1}).WithArgs("is", "...", "stuff")
				e.Add(ctx)

				ms := GetState(ctx)
				got := ms.GetEntry(MockCriteria{Args: []string{"this", "is", "cool", "stuff"}})
				So(got, ShouldNotBeNil)
				So(got.Runner, ShouldResemble, SimpleRunner{ExitCode: 1})

				leftover, misses := ResetState(ctx)
				So(leftover, ShouldHaveLength, 1)
				So(misses, ShouldBeNil)
			})

			Convey(`hit (limit)`, func() {
				e := NewEntry(SimpleRunner{ExitCode: 1}).WithArgs("is", "...", "stuff").WithLimit(1)
				e.Add(ctx)

				ms := GetState(ctx)
				got := ms.GetEntry(MockCriteria{Args: []string{"this", "is", "cool", "stuff"}})
				So(got, ShouldNotBeNil)
				So(got.Runner, ShouldResemble, SimpleRunner{ExitCode: 1})

				leftover, misses := ResetState(ctx)
				So(leftover, ShouldBeNil)
				So(misses, ShouldBeNil)
			})

			Convey(`miss`, func() {
				ms := GetState(ctx)
				got := ms.GetEntry(MockCriteria{Args: []string{"this", "is", "cool", "stuff"}})
				So(got, ShouldBeNil)

				leftover, misses := ResetState(ctx)
				So(leftover, ShouldBeNil)
				So(misses, ShouldResemble, []MockCriteria{
					{Args: []string{"this", "is", "cool", "stuff"}},
				})
			})

		})

		Convey(`GetInvocationEnvVar`, func() {
			e := NewEntry(SimpleRunner{ExitCode: 128})
			e.Add(ctx)

			ms := GetState(ctx)
			got := ms.GetEntry(MockCriteria{})
			So(got, ShouldNotBeNil)

			keyValue := strings.Split(ms.GetInvocationEnvVar(got), "=")
			url := keyValue[1]

			Convey(`can replay a Runner once`, func() {
				rsp, err := http.Get(url)
				So(err, ShouldBeNil)
				defer rsp.Body.Close()

				dec := gob.NewDecoder(rsp.Body)

				var r Runner
				So(dec.Decode(&r), ShouldBeNil)
				So(r, ShouldResemble, SimpleRunner{ExitCode: 128})

				Convey(`but not twice`, func() {
					rsp, err := http.Get(url)
					So(err, ShouldBeNil)
					defer rsp.Body.Close()
					So(rsp.StatusCode, ShouldEqual, http.StatusBadRequest)

					body, err := ioutil.ReadAll(rsp.Body)
					So(err, ShouldBeNil)
					So(string(body), ShouldResemble, "Bad invocation ID: 1")
				})
			})

			Convey(`rejects bogus urls`, func() {
				rsp, err := http.Get(url + "/whot")
				So(err, ShouldBeNil)
				defer rsp.Body.Close()
				So(rsp.StatusCode, ShouldEqual, http.StatusBadRequest)

				body, err := ioutil.ReadAll(rsp.Body)
				So(err, ShouldBeNil)
				So(string(body), ShouldStartWith, "Bad URL")
			})

			Convey(`rejects bogus methods`, func() {
				req, err := http.NewRequest("PUT", url, nil)
				So(err, ShouldBeNil)

				rsp, err := http.DefaultClient.Do(req)
				So(err, ShouldBeNil)
				defer rsp.Body.Close()
				So(rsp.StatusCode, ShouldEqual, http.StatusMethodNotAllowed)

				body, err := ioutil.ReadAll(rsp.Body)
				So(err, ShouldBeNil)
				So(string(body), ShouldStartWith, "Bad method")
			})
		})
	})

}

func TestGobName(t *testing.T) {
	t.Parallel()

	Convey(`gobName`, t, func() {
		So(gobName(SimpleRunner{}), ShouldResemble, "go.chromium.org/luci/common/exec/execmock.SimpleRunner")
		So(gobName(&SimpleRunner{}), ShouldResemble, "*go.chromium.org/luci/common/exec/execmock.SimpleRunner")

		So(gobName(100), ShouldResemble, "int")
	})
}
*/
