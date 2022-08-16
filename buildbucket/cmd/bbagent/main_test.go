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
	"os/exec"
	"path"
	"sync/atomic"
	"testing"
	"time"

	. "github.com/smartystreets/goconvey/convey"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	bbpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging/memlogger"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/luciexe"
)

func TestStopEventsInvokeErr(t *testing.T) {
	// If running as the subprocess with an envvar set, run the test
	if os.Getenv("INTERCEPT_CHECKREPORT") == "1" {
		Convey("Invoke error causes checkreport and exit", t, func() {
			ctx := memory.Use(context.Background())
			ctx = memlogger.Use(ctx)

			invokeErr := make(chan error)
			shutdownCh := newCloseOnceCh()
			canceledBuildCh := newCloseOnceCh()
			dispatcherErrorCh := make(chan error, 10)
			si := stopInfo{
				invokeErr,
				shutdownCh,
				canceledBuildCh,
				dispatcherErrorCh,
			}

			client := &testBBClient{}
			ci := clientInput{
				input: &bbpb.BBAgentArgs{
					Build: &bbpb.Build{Id: 123},
				},
				bbclient: client,
			}
			var fatalUpdateBuildErrorSlot atomic.Value
			go si.stopEvents(ctx, ci, &fatalUpdateBuildErrorSlot)
			invokeErr <- errors.New("test an error")
			// Ensure that an UpdateBuild was sent with INFRA_FAILURE
			So(client.requests[0].Build.Status, ShouldEqual, bbpb.Status_INFRA_FAILURE)

		})
	}

	// Invoke the test binary as a subprocess to assert that the error causes
	// the program to exit with status code 1.
	cmd := exec.Command(os.Args[0], "-test.run=TestStopEventsInvokeErr")
	cmd.Env = append(os.Environ(), "INTERCEPT_CHECKREPORT=1")
	err := cmd.Run()

	if e, ok := err.(*exec.ExitError); ok && !e.Success() {
		return
	}
	t.Fatalf("process ran with err %v, want exit status 1", err)

}

func TestStopEvents(t *testing.T) {

	ctx := memory.Use(context.Background())
	ctx = memlogger.Use(ctx)

	// If running as the subprocess with an envvar set, run the test
	Convey("Error in dispatcherErrch causes shutdown", t, func() {
		invokeErr := make(chan error)
		shutdownCh := newCloseOnceCh()
		canceledBuildCh := newCloseOnceCh()
		dispatcherErrorCh := make(chan error, 10)
		si := stopInfo{
			invokeErr,
			shutdownCh,
			canceledBuildCh,
			dispatcherErrorCh,
		}
		client := &testBBClient{}
		ci := clientInput{
			input: &bbpb.BBAgentArgs{
				Build: &bbpb.Build{Id: 123},
			},
			bbclient: client,
		}
		var fatalUpdateBuildErrorSlot atomic.Value
		go si.stopEvents(ctx, ci, &fatalUpdateBuildErrorSlot)

		testErr := status.Errorf(codes.InvalidArgument, "%s", "test error")
		dispatcherErrorCh <- testErr
		time.Sleep(2 * time.Second)
		err := fatalUpdateBuildErrorSlot.Load().(error)
		So(err, ShouldResemble, testErr)
		_, ok := (<-shutdownCh.ch)
		So(ok, ShouldEqual, false)
	})

	Convey("Error in canceledBuildCh closes shutdownCh()", t, func() {
		invokeErr := make(chan error)
		shutdownCh := newCloseOnceCh()
		canceledBuildCh := newCloseOnceCh()
		dispatcherErrorCh := make(chan error, 10)
		si := stopInfo{
			invokeErr,
			shutdownCh,
			canceledBuildCh,
			dispatcherErrorCh,
		}
		client := &testBBClient{}
		ci := clientInput{
			input: &bbpb.BBAgentArgs{
				Build: &bbpb.Build{Id: 123},
			},
			bbclient: client,
		}
		var fatalUpdateBuildErrorSlot atomic.Value
		go si.stopEvents(ctx, ci, &fatalUpdateBuildErrorSlot)
		canceledBuildCh.close()
		time.Sleep(2 * time.Second)
		_, ok := (<-shutdownCh.ch)
		So(ok, ShouldEqual, false)
	})

}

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
