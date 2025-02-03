// Copyright 2025 The LUCI Authors.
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

package sdlogger

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"runtime"
	"time"

	vkit "cloud.google.com/go/errorreporting/apiv1beta1"
	errorreportingpb "cloud.google.com/go/errorreporting/apiv1beta1/errorreportingpb"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/sync/dispatcher"
	"go.chromium.org/luci/common/sync/dispatcher/buffer"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Reporter struct {
	projectName    string
	serviceContext *errorreportingpb.ServiceContext
	onError        dispatcher.ErrorFn[*errorreportingpb.ReportErrorEventRequest]
	rawClient      *vkit.ReportErrorsClient
	errorSink      dispatcher.Channel[*errorreportingpb.ReportErrorEventRequest]
}

type Entry struct {
	Error error
	Req   *http.Request // if error is associated with a request.
	User  string        // an identifier for the user affected by the error
	Stack []byte

	FilePath     string
	LineNumber   int
	FunctionName string
}

// ReportHighLevelEntry. Much of this logic is copied from cloud.google.com/go/errorreorting.
//
// That is okay. Google owns both pieces of code and they are both Apache-Licensed.
func (r *Reporter) ReportHighLevelEntry(entry Entry) *errorreportingpb.ReportErrorEventRequest {
	var stack string
	if entry.Stack != nil {
		stack = string(entry.Stack)
	} else {
		var buf [16 * 1024]byte
		stack = chopStack(buf[0:runtime.Stack(buf[:], false)])
	}
	message := entry.Error.Error() + "\n" + stack

	var errorContext *errorreportingpb.ErrorContext
	if r := entry.Req; r != nil {
		errorContext = &errorreportingpb.ErrorContext{
			HttpRequest: &errorreportingpb.HttpRequestContext{
				Method:    r.Method,
				Url:       r.Host + r.RequestURI,
				UserAgent: r.UserAgent(),
				Referrer:  r.Referer(),
				RemoteIp:  r.RemoteAddr,
			},
		}
	}

	if entry.User != "" {
		if errorContext == nil {
			errorContext = &errorreportingpb.ErrorContext{}
		}
		errorContext.User = entry.User
	}

	errorContext.ReportLocation = &errorreportingpb.SourceLocation{
		FilePath:     entry.FilePath,
		LineNumber:   int32(entry.LineNumber),
		FunctionName: entry.FunctionName,
	}

	// Circumvent a bug where stack traces are not being reported correctly.
	// b/393441287
	if errorContext.ReportLocation.FilePath == "" {
		errorContext.ReportLocation.FilePath = "fake-file.go"
	}
	if errorContext.ReportLocation.LineNumber == 0  {
		errorContext.ReportLocation.LineNumber = 1
	}

	return &errorreportingpb.ReportErrorEventRequest{
		ProjectName: r.projectName,
		Event: &errorreportingpb.ReportedErrorEvent{
			EventTime:      timestamppb.New(time.Now()),
			ServiceContext: r.serviceContext,
			Message:        message,
			Context:        errorContext,
		},
	}
}

// chopStack trims a stack trace so that the function which panics or calls
// Report is first.
//
// This code is copied verbatim from cloud.google.com/go/errorreporting
// That is okay. Google owns both pieces of code and they are both Apache-Licensed.
func chopStack(s []byte) string {
	f := []byte("cloud.google.com/go/errorreporting.(*Client).Report")

	lfFirst := bytes.IndexByte(s, '\n')
	if lfFirst == -1 {
		return string(s)
	}
	stack := s[lfFirst:]
	panicLine := bytes.Index(stack, f)
	if panicLine == -1 {
		return string(s)
	}
	stack = stack[panicLine+1:]
	for i := 0; i < 2; i++ {
		nextLine := bytes.IndexByte(stack, '\n')
		if nextLine == -1 {
			return string(s)
		}
		stack = stack[nextLine+1:]
	}
	return string(s[:lfFirst+1]) + string(stack)
}

func (r *Reporter) Close() {
	r.rawClient.Close()
	close(r.errorSink.C)
	// Do we want to wait synchronously here? ¯\_(ツ)_/¯
	<-r.errorSink.DrainC
}

type ReporterParams struct {
	CloudProject   string
	ServiceName    string
	ServiceVersion string
}

func (p ReporterParams) MakeReporter(ctx context.Context, opts ...option.ClientOption) (*Reporter, error) {
	onError := func(_ *buffer.Batch[*errorreportingpb.ReportErrorEventRequest], e error) bool {
		// TODO(crbug/1204640): s/Warningf/Errorf once "Error Reporting" is itself
		// more reliable.
		logging.Warningf(ctx, "Error Reporting could not log error: %s", e)
		// never retry!
		return false
	}

	// Steal the cloud-provider error-reporting wrapper's default.
	if p.ServiceName == "" {
		p.ServiceName = "goapp"
	}
	rawClient, err := vkit.NewReportErrorsClient(ctx, opts...)
	if err != nil {
		return nil, err
	}
	projectName := fmt.Sprintf("projects/%s", p.CloudProject)
	serviceContext := &errorreportingpb.ServiceContext{
		Service: p.ServiceName,
		Version: p.ServiceVersion,
	}

	sendFn := func(data *buffer.Batch[*errorreportingpb.ReportErrorEventRequest]) error {
		for _, event := range data.Data {
			if _, err := rawClient.ReportErrorEvent(ctx, event.Item); err != nil {
				return err
			}
		}
		return nil
	}

	channelOpts := &dispatcher.Options[*errorreportingpb.ReportErrorEventRequest]{
		ErrorFn: onError,
	}

	errorSink, err := dispatcher.NewChannel(ctx, channelOpts, sendFn)
	if err != nil {
		return nil, err
	}

	return &Reporter{
		projectName:    projectName,
		serviceContext: serviceContext,
		onError:        onError,
		rawClient:      rawClient,
		errorSink:      errorSink,
	}, nil
}
