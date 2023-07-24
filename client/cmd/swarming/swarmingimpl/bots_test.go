// Copyright 2018 The LUCI Authors.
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

package swarmingimpl

import (
	"bytes"
	"context"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
	swarming "go.chromium.org/luci/swarming/proto/api_v2"
)

func botsExpectErr(argv []string, errLike string) {
	b := botsRun{}
	b.Init(&testAuthFlags{})
	fullArgv := append([]string{"-server", "http://localhost:9050"}, argv...)
	err := b.GetFlags().Parse(fullArgv)
	So(err, ShouldBeNil)
	So(b.Parse(), ShouldErrLike, errLike)
}

func TestBotsParse(t *testing.T) {
	Convey(`Make sure that Parse fails with -quiet without -json.`, t, func() {
		botsExpectErr([]string{"-quiet"}, "specify -json")
	})

	Convey(`Make sure that Parse fails with -count and -field.`, t, func() {
		botsExpectErr([]string{"-count", "-field", "myField"}, "-field cannot")
	})
}

func createMockWriteFile(expectedFilePath string, expectedOutput []byte) OutputFileFn {
	return func(filepath string, actual []byte) error {
		So(filepath, ShouldEqual, expectedFilePath)
		So(actual, ShouldEqual, expectedOutput)
		return nil
	}
}

func TestFileOutput(t *testing.T) {
	expectedDims := []*swarming.StringPair{
		&swarming.StringPair{
			Key:   "a",
			Value: "b",
		},
		&swarming.StringPair{
			Key:   "c",
			Value: "d",
		},
	}
	expectedCount := &swarming.BotsCount{
		Count: 10,
		Busy:  6,
		Dead:  4,
	}
	expectedBots := &swarming.BotInfoListResponse{
		Items: []*swarming.BotInfo{
			{
				BotId: "bot1",
			},
			{
				BotId: "bot2",
			},
		},
	}
	ctx := context.Background()
	service := &testService{
		countBots: func(ctx context.Context, dims []*swarming.StringPair) (*swarming.BotsCount, error) {
			for _, dim := range dims {
				So(dim, ShouldBeIn, expectedDims)
			}
			So(dims, ShouldHaveLength, len(expectedDims))
			return expectedCount, nil
		},
		listBots: func(ctx context.Context, dims []*swarming.StringPair) (*swarming.BotInfoListResponse, error) {
			// Sometimes the argument parser ends up creating these arguments in
			// different order. These two checks ensure that dims is equal to expected dims.
			for _, dim := range dims {
				So(dim, ShouldBeIn, expectedDims)
			}
			So(dims, ShouldHaveLength, len(expectedDims))
			return expectedBots, nil
		},
	}
	Convey(`Count is correctly written out when -count is specified`, t, func() {
		b := botsRun{}
		b.Init(&testAuthFlags{})
		b.dimensions = map[string]string{"a": "b", "c": "d"}
		expected, err := DefaultProtoMarshalOpts.Marshal(expectedCount)
		// we append a newline (10) to end of buffer as that is expected
		expected = append(expected, 10)
		So(err, ShouldBeNil)
		outfile := "count.json"
		b.outfile = outfile
		writeFile := createMockWriteFile(outfile, expected)
		b.count = true
		out := new(bytes.Buffer)
		err = b.bots(ctx, service, out, writeFile)
		actual := out.Bytes()
		So(err, ShouldBeNil)
		So(actual, ShouldEqual, expected)
	})

	Convey(`List bots is correctly outputted`, t, func() {
		b := botsRun{}
		b.Init(&testAuthFlags{})
		b.dimensions = map[string]string{"a": "b", "c": "d"}
		expected, err := DefaultProtoMarshalOpts.Marshal(expectedBots)
		expected = append(expected, 10)
		So(err, ShouldBeNil)
		outfile := "bots.json"
		b.outfile = outfile
		out := new(bytes.Buffer)
		writeFile := createMockWriteFile(outfile, expected)
		b.count = false
		err = b.bots(ctx, service, out, writeFile)
		So(err, ShouldBeNil)
		actual := out.Bytes()
		So(actual, ShouldEqual, expected)
	})
}
