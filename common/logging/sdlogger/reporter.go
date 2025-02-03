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
	"sync"
	"time"

	vkit "cloud.google.com/go/errorreporting/apiv1beta1"
	errorreportingpb "cloud.google.com/go/errorreporting/apiv1beta1/errorreportingpb"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/sync/dispatcher"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const numWorkers = 10

const maxChannelCapacity = 1000

// Reporter reports errors using the error reporting proto interface.
//
// Creating one of these will leak goroutines if you don't close it.
type Reporter struct {
	projectName    string
	serviceContext *errorreportingpb.ServiceContext
	onError        dispatcher.ErrorFn[*errorreportingpb.ReportErrorEventRequest]
	rawClient      *vkit.ReportErrorsClient
	errorChan      chan *errorreportingpb.ReportErrorEventRequest
	waitGroup      *sync.WaitGroup
}

// Etnry is an error reporting entry.
type Entry struct {
	Error error
	Req   *http.Request // if error is associated with a request.
	User  string        // an identifier for the user affected by the error
	Stack []byte

	FilePath     string
	LineNumber   int
	FunctionName string
}

// ReportHighLevelEntry. Much of this logic is copied from cloud.google.com/go/errorreporting.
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

	if errorContext == nil {
		errorContext = &errorreportingpb.ErrorContext{}
	}

	if entry.User != "" {
		errorContext.User = entry.User
	}

	errorContext.ReportLocation = &errorreportingpb.SourceLocation{
		FilePath:     entry.FilePath,
		LineNumber:   int32(entry.LineNumber),
		FunctionName: entry.FunctionName,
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

// Close prevents new error messages from being created and waits for existing ones to finish.
func (r *Reporter) Close() {
	close(r.errorChan)
	r.waitGroup.Wait()
}

// ReporterParams contains the stuff you need to make a new reporter.
type ReporterParams struct {
	CloudProject   string
	ServiceName    string
	ServiceVersion string
}

// MakeReporter makes a new reporter.
func (p ReporterParams) MakeReporter(ctx context.Context, opts ...option.ClientOption) (*Reporter, error) {
	onError := func(e error) bool {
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

	errorChan := make(chan *errorreportingpb.ReportErrorEventRequest, maxChannelCapacity)

	var wg sync.WaitGroup
	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				item, ok := <-errorChan
				if !ok {
					return
				}
				_, err := rawClient.ReportErrorEvent(ctx, item)
				if err != nil {
					onError(err)
				}
			}
		}()
	}

	return &Reporter{
		projectName:    projectName,
		serviceContext: serviceContext,
		rawClient:      rawClient,
		errorChan:      errorChan,
		waitGroup:      &wg,
	}, nil
}
