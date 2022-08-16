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

package main

import (
	"context"
	"os"
	"path"
	"testing"

	. "github.com/smartystreets/goconvey/convey"

	bbpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging/memlogger"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/luciexe"
)

func TestReadyToFinalize(t *testing.T) {
	ctx := memory.Use(context.Background())
	ctx = memlogger.Use(ctx)

	// set up outputFlag
	dir, err := os.MkdirTemp("", "example")
	if err != nil {
		t.Fatalf("Error setting up tempdir, %s", err.Error())
	}
	defer func() {
		if e := os.RemoveAll(dir); e != nil {
			t.Fatalf("Error removing tempdir, %s", err.Error())
		}
	}()

	finalBuild := &bbpb.Build{}

	Convey("Ready to finalize: success", t, func() {

		outputPath := path.Join(dir, "testout.json")
		outputFlag := &luciexe.OutputFlag{Path: outputPath}

		isReady := readyToFinalize(ctx, finalBuild, nil, nil, outputFlag)
		So(isReady, ShouldEqual, true)

	})

	Convey("Not ready to finalize: fatal error not nil", t, func() {
		outputPath := path.Join(dir, "testout.json")
		outputFlag := &luciexe.OutputFlag{Path: outputPath}
		isReady := readyToFinalize(ctx, finalBuild, errors.New("Fatal Error Happened"), nil, outputFlag)
		So(isReady, ShouldEqual, false)

	})

	Convey("Not ready to finalize: output flag has wrong extension", t, func() {
		outputPath := path.Join(dir, "testout")
		outputFlag := &luciexe.OutputFlag{Path: outputPath}
		isReady := readyToFinalize(ctx, finalBuild, errors.New("Fatal Error Happened"), nil, outputFlag)
		So(isReady, ShouldEqual, false)
	})

}
