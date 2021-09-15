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

package common

import (
	"testing"

	. "github.com/smartystreets/goconvey/convey"
)

func TestChainedPageToken(t *testing.T) {
	t.Parallel()

	Convey("Extend/PrevChainedToken", t, func() {
		firstPageToken := ChainedPageToken{}
		secondPageToken := firstPageToken.Extend("page token 1")
		thirdPageToken := secondPageToken.Extend("page token 2")

		So(thirdPageToken.GetCurrentToken(), ShouldEqual, "page token 2")

		reterivedSecondPageToken, err := thirdPageToken.PrevChainedToken()
		So(err, ShouldEqual, nil)
		So(reterivedSecondPageToken.GetCurrentToken(), ShouldEqual, "page token 1")

		reterivedFirstPageToken, err := reterivedSecondPageToken.PrevChainedToken()
		So(err, ShouldEqual, nil)
		So(reterivedFirstPageToken.GetCurrentToken(), ShouldEqual, "")

		reterivedZerothPageToken, err := reterivedFirstPageToken.PrevChainedToken()
		So(err, ShouldEqual, ErrNoPrevPage)
		So(reterivedZerothPageToken, ShouldEqual, nil)
	})

	Convey("Encode/Decode", t, func() {
		firstPage := ChainedPageToken{}
		secondPage := firstPage.Extend("page token 1")
		thirdPage := secondPage.Extend("page token 2")

		thirdPageTokenStr := thirdPage.EncodeToString()
		decodedThirdPageToken, err := ChainedPageTokenFromStr(thirdPageTokenStr)
		So(err, ShouldEqual, nil)
		So(decodedThirdPageToken.GetCurrentToken(), ShouldEqual, "page token 2")

		decodedSecondPageToken, err := decodedThirdPageToken.PrevChainedToken()
		So(err, ShouldEqual, nil)
		So(decodedSecondPageToken.GetCurrentToken(), ShouldEqual, "page token 1")

		decodedFirstPagToken, err := decodedSecondPageToken.PrevChainedToken()
		So(err, ShouldEqual, nil)
		So(decodedFirstPagToken.GetCurrentToken(), ShouldEqual, "")
	})

	Convey("The first chained page token should not encode to an empty string", t, func() {
		firstPageToken := ChainedPageToken{}
		firstPageTokenStr := firstPageToken.EncodeToString()

		So(firstPageTokenStr, ShouldNotEqual, "")

		parsedFirstPageToken, err := ChainedPageTokenFromStr(firstPageTokenStr)
		So(err, ShouldBeNil)

		reterivedZerothPage, err := parsedFirstPageToken.PrevChainedToken()
		So(err, ShouldEqual, ErrNoPrevPage)
		So(reterivedZerothPage, ShouldBeNil)
	})

	Convey("different representation of the first page token should work the same", t, func() {
		nonNilToken := &ChainedPageToken{}

		var nilToken ChainedPageToken
		secondPageToken := nilToken.Extend("page token 1")
		thirdPageToken := secondPageToken.Extend("page token 2")

		So(nilToken.GetCurrentToken(), ShouldEqual, nonNilToken.GetCurrentToken())
		So(nilToken.EncodeToString(), ShouldEqual, nonNilToken.EncodeToString())

		reterivedSecondPageToken, err := thirdPageToken.PrevChainedToken()
		So(err, ShouldEqual, nil)
		So(reterivedSecondPageToken.GetCurrentToken(), ShouldEqual, "page token 1")

		reterivedFirstPageToken, err := reterivedSecondPageToken.PrevChainedToken()
		So(err, ShouldEqual, nil)
		So(reterivedFirstPageToken.GetCurrentToken(), ShouldEqual, "")
		So(reterivedFirstPageToken.EncodeToString(), ShouldEqual, nonNilToken.EncodeToString())

		reterivedZerothPageToken, err := reterivedFirstPageToken.PrevChainedToken()
		So(err, ShouldEqual, ErrNoPrevPage)
		So(reterivedZerothPageToken, ShouldEqual, nil)
	})
}
