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

func TestFileOutput(t *testing.T) {
	stdout := out
	out = new(bytes.Buffer)
	defer func() { out = stdout }()
	b := botsRun{}
	b.Init(&testAuthFlags{})
	mockWriteFile := func(expectedFilePath string, expectedOutput []byte) {
		writeFile = func(filepath string, actual []byte) error {
			So(filepath, ShouldEqual, expectedFilePath)
			So(actual, ShouldEqual, expectedOutput)
			return nil
		}
	}
	// At the end of this function reset everything
	writeFileBak := writeFile
	defer func() { writeFile = writeFileBak }()
	b.dimensions = map[string]string{"a": "b", "c": "d"}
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
	expectedBots := []*swarming.BotInfo{
		&swarming.BotInfo{
			BotId: "bot1",
		},
		&swarming.BotInfo{
			BotId: "bot2",
		},
	}
	ctx := context.Background()
	service := &testService{
		countBots: func(ctx context.Context, dims []*swarming.StringPair) (*swarming.BotsCount, error) {
			So(dims, ShouldEqual, expectedDims)
			return expectedCount, nil
		},
		listBots: func(ctx context.Context, dims []*swarming.StringPair) ([]*swarming.BotInfo, error) {
			So(dims, ShouldEqual, expectedDims)
			return expectedBots, nil
		},
	}
	Convey(`Count is correctly written out when -count is specified`, t, func() {
		expected, err := DefaultProtoMarshalOpts.Marshal(expectedCount)
		// we append a newline (10) to end of buffer as that is expected
		expected = append(expected, 10)
		So(err, ShouldBeNil)
		outfile := "count.json"
		b.outfile = outfile
		mockWriteFile(outfile, expected)
		b.count = true
		defer func() { b.count = false }()
		err = b.bots(ctx, service)
		actual := out.(*bytes.Buffer).Bytes()
		defer func() { out.(*bytes.Buffer).Reset() }()
		So(err, ShouldBeNil)
		So(actual, ShouldEqual, expected)
	})

	Convey(`List bots is correctly outputted`, t, func() {
		expected, err := showBots(expectedBots)
		expected = append(expected, 10)
		So(err, ShouldBeNil)
		outfile := "bots.json"
		b.outfile = outfile
		mockWriteFile(outfile, expected)
		b.count = false
		err = b.bots(ctx, service)
		So(err, ShouldBeNil)
		actual := out.(*bytes.Buffer).Bytes()
		defer func() { out.(*bytes.Buffer).Reset() }()
		So(actual, ShouldEqual, expected)
	})
}

func TestShowBots(t *testing.T) {
	Convey(`showBots appends proto messages correctly`, t, func() {
		expectedBots := []*swarming.BotInfo{
			&swarming.BotInfo{
				BotId: "bot1",
			},
			&swarming.BotInfo{
				BotId: "bot2",
			},
		}
		actual, err := showBots(expectedBots)
		So(err, ShouldBeNil)
		expected := `[
  {
    "bot_id": "bot1"
  },
  {
    "bot_id": "bot2"
  }
]`
		So(string(actual), ShouldEqual, expected)
	})
}
